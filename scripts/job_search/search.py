"""CLI worker for collecting, enriching, filtering, deduplicating, and AI-summarizing IT jobs."""

from __future__ import annotations

import argparse
import json
import logging
import sys
from dataclasses import asdict, dataclass
from pathlib import Path

from config import AppConfig, build_adhoc_queries
from enricher import enrich_jobs_parallel
from filters import (
    is_job_expired,
    is_transient_filter_reason,
    passes_keyword_filter,
    passes_location_filter,
    passes_summary_location_check,
)
from models import JobPost, JobSummary, compute_job_fingerprint
from sources.github_jobs import collect_github_vn_jobs
from sources.rss_alerts import collect_rss_jobs
from sources.search_api import collect_search_api_jobs, resolve_search_provider
from storage import JobStorage
from summarizer import generate_cv_advice, resolve_ai_provider, summarize_jobs_batch

logger = logging.getLogger("job_worker")


@dataclass
class RunStats:
    """Counters for a single pipeline execution."""

    collected: int = 0
    already_seen: int = 0
    filtered_out: int = 0
    rejected_ai: int = 0
    ai_errors: int = 0
    notified: int = 0


def _configure_logging(verbose: bool = False, json_mode: bool = False) -> None:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    if hasattr(sys.stderr, "reconfigure"):
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")

    level = logging.DEBUG if verbose else logging.INFO
    stream = sys.stderr if json_mode else sys.stdout
    logging.basicConfig(
        level=level,
        stream=stream,
        format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
        datefmt="%Y-%m-%d %H:%M:%S",
    )


def _deduplicate_batch(jobs: list[JobPost]) -> list[JobPost]:
    seen_hashes: set[str] = set()
    unique: list[JobPost] = []
    for job in jobs:
        url_hash = job.url_hash
        if url_hash not in seen_hashes:
            seen_hashes.add(url_hash)
            unique.append(job)
    return unique


def _should_enable_github_jobs(config: AppConfig) -> bool:
    val = config.enable_github_vn_jobs
    if val in {"true", "1", "yes", "on"}:
        return True
    if val in {"false", "0", "no", "off", "none"}:
        return False
    # "auto": enable alongside Search API so isolated RSS-only tests stay deterministic
    return resolve_search_provider(config) != "none"


def _should_enrich_jd(config: AppConfig) -> bool:
    val = config.enable_jd_enrich
    if val in {"true", "1", "yes", "on"}:
        return True
    if val in {"false", "0", "no", "off", "none"}:
        return False
    # "auto": enable whenever either Search API or AI is active
    return resolve_search_provider(config) != "none" or resolve_ai_provider(config) != "none"


def _serialize_job(job: JobPost, summary: JobSummary, fingerprint: str = "") -> dict:
    return {
        "url_hash": job.url_hash,
        "short_id": job.short_id,
        "fingerprint": fingerprint,
        "title": job.title,
        "url": job.canonical_url,
        "source": job.source,
        "published_at": job.published_at,
        "role": summary.role,
        "company": summary.company,
        "level": summary.level,
        "location": summary.location,
        "tech_stack": summary.tech_stack,
        "requirements": summary.requirements,
        "benefits": summary.benefits,
        "salary": summary.salary,
        "work_mode": summary.work_mode,
        "deadline": summary.deadline or job.deadline,
        "reason": summary.reason,
        "score": summary.score,
        "used_ai": summary.used_ai,
    }


def run_scan(
    config: AppConfig,
    dry_run: bool = False,
    adhoc_query: str = "",
) -> tuple[RunStats, list[dict]]:
    """Execute one collect -> filter -> enrich -> summarize -> dedup cycle."""
    storage = JobStorage(config.db_path)
    stats = RunStats()

    effective_config = config
    if adhoc_query.strip():
        effective_config = AppConfig(
            **{
                **config.__dict__,
                "search_queries": build_adhoc_queries(adhoc_query),
            }
        )

    rss_jobs = collect_rss_jobs(
        effective_config.rss_feeds,
        timeout_seconds=effective_config.request_timeout_seconds,
    )
    github_jobs = (
        collect_github_vn_jobs(
            effective_config.github_jobs_repos,
            github_token=effective_config.github_token,
            timeout_seconds=effective_config.request_timeout_seconds,
        )
        if _should_enable_github_jobs(effective_config)
        else []
    )
    search_jobs = collect_search_api_jobs(effective_config)
    all_jobs = _deduplicate_batch(rss_jobs + github_jobs + search_jobs)
    stats.collected = len(all_jobs)

    matched_jobs: list[dict] = []
    candidates: list[JobPost] = []
    for job in all_jobs:
        if storage.is_seen(job.url_hash):
            stats.already_seen += 1
            continue

        passed, reason = passes_keyword_filter(
            job,
            effective_config,
            required_query=adhoc_query,
        )
        if not passed:
            stats.filtered_out += 1
            logger.debug("Filtered out (%s): %s", reason, job.title)
            # CRITICAL FIX: Never poison SQLite for items that only missed an ad-hoc query keyword!
            if not dry_run and not is_transient_filter_reason(reason):
                storage.save_job(job, status="filtered_out")
            continue

        candidates.append(job)

    # Enrich surviving candidates with full JD HTML / JSON-LD metadata before AI scoring
    if candidates and _should_enrich_jd(effective_config):
        candidates = enrich_jobs_parallel(
            candidates,
            timeout_seconds=min(effective_config.request_timeout_seconds, 10),
        )
        post_enrich_candidates: list[JobPost] = []
        for job in candidates:
            expired, exp_reason = is_job_expired(
                job,
                max_age_days=effective_config.max_job_age_days,
            )
            if expired:
                stats.filtered_out += 1
                logger.debug("Filtered out after JD enrich (%s): %s", exp_reason, job.title)
                if not dry_run:
                    storage.save_job(job, status="filtered_out")
                continue
            loc_ok, loc_reason = passes_location_filter(job, effective_config)
            if not loc_ok:
                stats.filtered_out += 1
                logger.debug("Filtered out location after JD enrich (%s): %s", loc_reason, job.title)
                if not dry_run:
                    storage.save_job(job, status="filtered_out")
                continue
            post_enrich_candidates.append(job)
        candidates = post_enrich_candidates

    summaries = summarize_jobs_batch(candidates, effective_config, batch_size=10)
    seen_batch_fingerprints: set[str] = set()

    for job, summary in zip(candidates, summaries):
        # Do NOT falsely notify or permanently mark jobs when AI provider suffered a transient error
        if summary.ai_failed:
            stats.ai_errors += 1
            logger.warning("Skipping DB save due to transient AI error: %s", job.title)
            continue

        if not summary.is_relevant or summary.score < effective_config.min_ai_score:
            stats.rejected_ai += 1
            logger.info(
                "Skipped (score=%d, relevant=%s): %s | %s",
                summary.score,
                summary.is_relevant,
                job.title,
                summary.reason,
            )
            if not dry_run:
                storage.save_job(job, status="rejected_ai", summary=summary)
            continue

        sum_loc_ok, sum_loc_reason = passes_summary_location_check(summary, effective_config)
        if not sum_loc_ok:
            stats.filtered_out += 1
            logger.info("Skipped outside target location (%s - %s): %s", summary.location, sum_loc_reason, job.title)
            if not dry_run:
                storage.save_job(job, status="filtered_out", summary=summary)
            continue

        fp = compute_job_fingerprint(summary.company, summary.role, summary.location)
        if fp and (
            fp in seen_batch_fingerprints
            or storage.is_duplicate_fingerprint(fp, exclude_url_hash=job.url_hash)
        ):
            stats.already_seen += 1
            logger.info("Skipped cross-platform duplicate (%s - %s): %s", summary.company, summary.role, job.canonical_url)
            if not dry_run:
                storage.save_job(job, status="duplicate_cross_post", summary=summary, fingerprint=fp)
            continue

        if fp:
            seen_batch_fingerprints.add(fp)

        stats.notified += 1
        if not dry_run:
            storage.save_job(job, status="notified", summary=summary, fingerprint=fp)
        matched_jobs.append(_serialize_job(job, summary, fingerprint=fp))

    return stats, matched_jobs


def _parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Python worker thu thập, bóc tách & tóm tắt tin tuyển dụng Intern/Fresher IT."
    )
    parser.add_argument("--env", type=Path, default=None, help="Đường dẫn file .env")
    parser.add_argument("--db", type=Path, default=None, help="Đường dẫn file SQLite jobs.db")
    parser.add_argument("--query", type=str, default="", help="Từ khóa tìm kiếm bổ sung cho lần quét này")
    parser.add_argument("--dry-run", action="store_true", help="Chạy thử không lưu vào SQLite")
    parser.add_argument("--emit-json", action="store_true", help="Xuất kết quả quét dạng JSON ra stdout")
    parser.add_argument("--json", action="store_true", help="Xuất JSON cho --stats hoặc --recent")
    parser.add_argument("--stats", action="store_true", help="In thống kê SQLite rồi thoát")
    parser.add_argument("--recent", type=int, default=0, help="Lấy N tin mới nhất đã lưu trong SQLite")
    parser.add_argument(
        "--advise-json",
        action="store_true",
        help="Đọc JSON {'job': ..., 'cv_profile': ...} từ stdin và trả về gợi ý CV/Phỏng vấn",
    )
    parser.add_argument("--verbose", "-v", action="store_true", help="Log chi tiết")
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = _parse_args(argv)
    json_mode = args.emit_json or args.json or args.advise_json
    _configure_logging(verbose=args.verbose, json_mode=json_mode)
    config = AppConfig.from_env(args.env)
    if args.db is not None:
        config.db_path = args.db

    if args.advise_json:
        raw_input = sys.stdin.read()
        payload_in = json.loads(raw_input) if raw_input.strip() else {}
        job_data = payload_in.get("job") or {}
        cv_profile = str(payload_in.get("cv_profile") or "")
        advice, used_ai = generate_cv_advice(job_data, cv_profile, config)
        print(json.dumps({"advice": advice, "used_ai": used_ai}, ensure_ascii=False))
        return 0

    storage = JobStorage(config.db_path)

    if args.stats:
        stats_data = storage.get_stats()
        if json_mode:
            print(json.dumps(stats_data, ensure_ascii=False))
        else:
            print("Thống kê SQLite:", stats_data)
        return 0

    if args.recent > 0:
        recent_jobs = storage.get_recent_jobs(limit=args.recent)
        if json_mode:
            print(json.dumps({"jobs": recent_jobs}, ensure_ascii=False))
        else:
            for item in recent_jobs:
                print(f"[{item['level']}] {item['role']} ({item['score']}/10) - {item['url']}")
        return 0

    logger.info(
        "Worker start | DB: %s | RSS: %d | Search: %s | AI: %s | Dry-run: %s | Query: %s",
        config.db_path,
        len(config.rss_feeds),
        resolve_search_provider(config),
        resolve_ai_provider(config),
        args.dry_run,
        args.query or "(default)",
    )

    stats, jobs = run_scan(config, dry_run=args.dry_run, adhoc_query=args.query)
    if args.emit_json:
        payload = {
            "stats": asdict(stats),
            "jobs": jobs,
            "search_provider": resolve_search_provider(config),
            "ai_provider": resolve_ai_provider(config),
            "rss_count": len(config.rss_feeds),
        }
        print(json.dumps(payload, ensure_ascii=False))
    else:
        print(f"Stats: {asdict(stats)}")
        for item in jobs:
            print(f"- [{item['level']}] {item['role']} ({item['score']}/10): {item['url']}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
