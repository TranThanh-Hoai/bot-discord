"""CLI worker for collecting, filtering, deduplicating, and AI-summarizing IT jobs."""

from __future__ import annotations

import argparse
import json
import logging
import sys
from dataclasses import asdict, dataclass
from pathlib import Path

from config import AppConfig, build_adhoc_queries
from filters import passes_keyword_filter
from models import JobPost, JobSummary
from sources.rss_alerts import collect_rss_jobs
from sources.search_api import collect_search_api_jobs, resolve_search_provider
from storage import JobStorage
from summarizer import resolve_ai_provider, summarize_jobs_batch

logger = logging.getLogger("job_worker")


@dataclass
class RunStats:
    """Counters for a single pipeline execution."""

    collected: int = 0
    already_seen: int = 0
    filtered_out: int = 0
    rejected_ai: int = 0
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


def _serialize_job(job: JobPost, summary: JobSummary) -> dict:
    return {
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
        "reason": summary.reason,
        "score": summary.score,
        "used_ai": summary.used_ai,
    }


def run_scan(
    config: AppConfig,
    dry_run: bool = False,
    adhoc_query: str = "",
) -> tuple[RunStats, list[dict]]:
    """Execute one collect -> filter -> summarize cycle and return stats + matched jobs."""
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
    search_jobs = collect_search_api_jobs(effective_config)
    all_jobs = _deduplicate_batch(rss_jobs + search_jobs)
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
            if not dry_run:
                storage.save_job(job, status="filtered_out")
            continue

        candidates.append(job)

    summaries = summarize_jobs_batch(candidates, effective_config, batch_size=20)
    for job, summary in zip(candidates, summaries):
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

        stats.notified += 1
        if not dry_run:
            storage.save_job(job, status="notified", summary=summary)
        matched_jobs.append(_serialize_job(job, summary))

    return stats, matched_jobs


def _parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Python worker thu thập & tóm tắt tin tuyển dụng Intern/Fresher IT."
    )
    parser.add_argument("--env", type=Path, default=None, help="Đường dẫn file .env")
    parser.add_argument("--query", type=str, default="", help="Từ khóa tìm kiếm bổ sung cho lần quét này")
    parser.add_argument("--dry-run", action="store_true", help="Chạy thử không lưu vào SQLite")
    parser.add_argument("--emit-json", action="store_true", help="Xuất kết quả quét dạng JSON ra stdout")
    parser.add_argument("--json", action="store_true", help="Xuất JSON cho --stats hoặc --recent")
    parser.add_argument("--stats", action="store_true", help="In thống kê SQLite rồi thoát")
    parser.add_argument("--recent", type=int, default=0, help="Lấy N tin mới nhất đã lưu trong SQLite")
    parser.add_argument("--verbose", "-v", action="store_true", help="Log chi tiết")
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = _parse_args(argv)
    json_mode = args.emit_json or args.json
    _configure_logging(verbose=args.verbose, json_mode=json_mode)
    config = AppConfig.from_env(args.env)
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
        "Worker start | RSS: %d | Search: %s | AI: %s | Dry-run: %s | Query: %s",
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
