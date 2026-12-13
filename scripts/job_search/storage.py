"""SQLite persistence layer for job deduplication and recent job lookup."""

from __future__ import annotations

import json
import sqlite3
from datetime import datetime, timezone
from pathlib import Path

from models import JobPost, JobSummary


class JobStorage:
    """Manages SQLite storage for seen and notified job posts."""

    def __init__(self, db_path: Path) -> None:
        self.db_path = Path(db_path)
        self.db_path.parent.mkdir(parents=True, exist_ok=True)
        self._init_db()

    def _connect(self) -> sqlite3.Connection:
        conn = sqlite3.connect(self.db_path)
        conn.row_factory = sqlite3.Row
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
                    created_at TEXT NOT NULL
                )
                """
            )
            conn.execute(
                "CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status)"
            )

    def is_seen(self, url_hash: str) -> bool:
        """Check whether a job URL hash has already been processed."""
        with self._connect() as conn:
            row = conn.execute(
                "SELECT 1 FROM jobs WHERE url_hash = ? LIMIT 1",
                (url_hash,),
            ).fetchone()
            return row is not None

    def save_job(
        self,
        job: JobPost,
        status: str,
        summary: JobSummary | None = None,
    ) -> None:
        """Persist a processed job record."""
        now_iso = datetime.now(timezone.utc).isoformat()
        summary_dict = (
            {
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
            if summary
            else {}
        )
        score = summary.score if summary else 0

        with self._connect() as conn:
            conn.execute(
                """
                INSERT OR REPLACE INTO jobs (
                    url_hash, canonical_url, title, source, published_at,
                    status, score, summary_json, created_at
                ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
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
        safe_limit = max(1, min(limit, 25))
        with self._connect() as conn:
            rows = conn.execute(
                """
                SELECT canonical_url, title, source, published_at, status, score, summary_json, created_at
                FROM jobs
                WHERE status = ?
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
            results.append(
                {
                    "title": row["title"],
                    "url": row["canonical_url"],
                    "source": row["source"],
                    "published_at": row["published_at"],
                    "score": int(row["score"] or 0),
                    "role": summary.get("role") or row["title"],
                    "company": summary.get("company") or "Xem trong link",
                    "level": summary.get("level") or "IT",
                    "location": summary.get("location") or "Chưa rõ",
                    "tech_stack": summary.get("tech_stack") or [],
                    "requirements": summary.get("requirements") or "",
                    "benefits": summary.get("benefits") or "",
                    "used_ai": bool(summary.get("used_ai", False)),
                    "created_at": row["created_at"],
                }
            )
        return results
