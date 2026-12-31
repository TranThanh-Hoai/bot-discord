"""SQLite persistence layer for job deduplication, cross-source fingerprinting, and lookup."""

from __future__ import annotations

import json
import sqlite3
from datetime import datetime, timedelta, timezone
from pathlib import Path

from models import JobPost, JobSummary, compute_job_fingerprint

EXTRA_JOB_COLUMNS: list[tuple[str, str]] = [
    ("fingerprint", "TEXT DEFAULT ''"),
    ("level", "TEXT DEFAULT ''"),
    ("company", "TEXT DEFAULT ''"),
    ("location", "TEXT DEFAULT ''"),
    ("tech_stack", "TEXT DEFAULT ''"),
    ("salary", "TEXT DEFAULT ''"),
    ("work_mode", "TEXT DEFAULT ''"),
    ("deadline", "TEXT DEFAULT ''"),
    ("report_count", "INTEGER DEFAULT 0"),
]


class JobStorage:
    """Manages WAL-enabled SQLite storage shared cleanly between Python worker and Go bot."""

    def __init__(self, db_path: Path) -> None:
        self.db_path = Path(db_path)
        self.db_path.parent.mkdir(parents=True, exist_ok=True)
        self._init_db()

    def _connect(self) -> sqlite3.Connection:
        conn = sqlite3.connect(self.db_path, timeout=10.0)
        conn.row_factory = sqlite3.Row
        conn.execute("PRAGMA journal_mode = WAL;")
        conn.execute("PRAGMA busy_timeout = 5000;")
        return conn

    def _init_db(self) -> None:
        with self._connect() as conn:
            conn.execute(
                """
                CREATE TABLE IF NOT EXISTS jobs (
                    url_hash TEXT PRIMARY KEY,
                    canonical_url TEXT NOT NULL,
                    title TEXT NOT NULL,
                    source TEXT NOT NULL,
                    published_at TEXT DEFAULT '',
                    status TEXT NOT NULL,
                    score INTEGER DEFAULT 0,
                    summary_json TEXT DEFAULT '{}',
                    created_at TEXT NOT NULL,
                    fingerprint TEXT DEFAULT '',
                    level TEXT DEFAULT '',
                    company TEXT DEFAULT '',
                    location TEXT DEFAULT '',
                    tech_stack TEXT DEFAULT '',
                    salary TEXT DEFAULT '',
                    work_mode TEXT DEFAULT '',
                    deadline TEXT DEFAULT '',
                    report_count INTEGER DEFAULT 0
                )
                """
            )
            existing_cols = {
                row["name"]
                for row in conn.execute("PRAGMA table_info(jobs)").fetchall()
            }
            for col_name, col_def in EXTRA_JOB_COLUMNS:
                if col_name not in existing_cols:
                    conn.execute(f"ALTER TABLE jobs ADD COLUMN {col_name} {col_def}")

            conn.execute("CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status)")
            conn.execute(
                "CREATE INDEX IF NOT EXISTS idx_jobs_status_created ON jobs(status, created_at DESC)"
            )
            conn.execute(
                "CREATE INDEX IF NOT EXISTS idx_jobs_fingerprint ON jobs(fingerprint, status)"
            )

    def is_seen(self, url_hash: str) -> bool:
        """Check whether a job URL hash has already been processed."""
        with self._connect() as conn:
            row = conn.execute(
                "SELECT 1 FROM jobs WHERE url_hash = ? LIMIT 1",
                (url_hash,),
            ).fetchone()
            return row is not None

    def is_duplicate_fingerprint(
        self,
        fingerprint: str,
        within_days: int = 14,
        exclude_url_hash: str = "",
    ) -> bool:
        """Check whether an identical job (same company + role + city) was already notified recently."""
        if not fingerprint:
            return False
        cutoff = (datetime.now(timezone.utc) - timedelta(days=max(1, within_days))).isoformat()
        with self._connect() as conn:
            row = conn.execute(
                """
                SELECT 1 FROM jobs
                WHERE fingerprint = ?
                  AND status = 'notified'
                  AND created_at >= ?
                  AND url_hash != ?
                LIMIT 1
                """,
                (fingerprint, cutoff, exclude_url_hash),
            ).fetchone()
            return row is not None

    def save_job(
        self,
        job: JobPost,
        status: str,
        summary: JobSummary | None = None,
        fingerprint: str = "",
    ) -> None:
        """Persist a processed job record with both structured columns and summary_json."""
        now_iso = datetime.now(timezone.utc).isoformat()
        if summary and not fingerprint:
            fingerprint = compute_job_fingerprint(
                summary.company,
                summary.role,
                summary.location,
            )

        summary_dict = (
            {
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
            if summary
            else {}
        )
        score = summary.score if summary else 0
        level = summary.level if summary else ""
        company = summary.company if summary else job.company_hint
        location = summary.location if summary else job.location_hint
        tech_csv = ",".join(summary.tech_stack) if summary and summary.tech_stack else ""
        salary = summary.salary if summary else job.salary_hint
        work_mode = summary.work_mode if summary else job.work_mode_hint
        deadline = (summary.deadline if summary and summary.deadline else job.deadline)

        with self._connect() as conn:
            conn.execute(
                """
                INSERT OR REPLACE INTO jobs (
                    url_hash, canonical_url, title, source, published_at,
                    status, score, summary_json, created_at,
                    fingerprint, level, company, location, tech_stack,
                    salary, work_mode, deadline, report_count
                ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
                    COALESCE((SELECT report_count FROM jobs WHERE url_hash = ?), 0)
                )
                """,
                (
                    job.url_hash,
                    job.canonical_url,
                    job.title,
                    job.source,
                    job.published_at,
                    status,
                    score,
                    json.dumps(summary_dict, ensure_ascii=False),
                    now_iso,
                    fingerprint,
                    level,
                    company,
                    location,
                    tech_csv,
                    salary,
                    work_mode,
                    deadline,
                    job.url_hash,
                ),
            )

    def get_stats(self) -> dict[str, int]:
        """Return counts grouped by processing status."""
        with self._connect() as conn:
            rows = conn.execute(
                "SELECT status, COUNT(*) AS cnt FROM jobs GROUP BY status"
            ).fetchall()
        stats = {row["status"]: int(row["cnt"]) for row in rows}
        stats["total"] = sum(stats.values())
        return stats

    def get_recent_jobs(self, limit: int = 5, status: str = "notified") -> list[dict]:
        """Return the most recently saved jobs for a given status."""
        safe_limit = max(1, min(limit, 50))
        with self._connect() as conn:
            rows = conn.execute(
                """
                SELECT url_hash, canonical_url, title, source, published_at, status, score,
                       summary_json, created_at, level, company, location, salary, work_mode, deadline
                FROM jobs
                WHERE status = ? AND COALESCE(report_count, 0) < 2
                ORDER BY created_at DESC
                LIMIT ?
                """,
                (status, safe_limit),
            ).fetchall()

        results: list[dict] = []
        for row in rows:
            try:
                summary = json.loads(row["summary_json"] or "{}")
            except json.JSONDecodeError:
                summary = {}
            url_hash = str(row["url_hash"] or "")
            results.append(
                {
                    "url_hash": url_hash,
                    "short_id": url_hash[:12],
                    "title": row["title"],
                    "url": row["canonical_url"],
                    "source": row["source"],
                    "published_at": row["published_at"],
                    "score": int(row["score"] or 0),
                    "role": summary.get("role") or row["title"],
                    "company": row["company"] or summary.get("company") or "Xem trong link",
                    "level": row["level"] or summary.get("level") or "IT",
                    "location": row["location"] or summary.get("location") or "Chưa rõ",
                    "tech_stack": summary.get("tech_stack") or [],
                    "requirements": summary.get("requirements") or "",
                    "benefits": summary.get("benefits") or "",
                    "salary": row["salary"] or summary.get("salary") or "",
                    "work_mode": row["work_mode"] or summary.get("work_mode") or "",
                    "deadline": row["deadline"] or summary.get("deadline") or "",
                    "used_ai": bool(summary.get("used_ai", False)),
                    "created_at": row["created_at"],
                }
            )
        return results
