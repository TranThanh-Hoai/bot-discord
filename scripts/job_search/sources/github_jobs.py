"""Public GitHub Issues job board collector (e.g. awesome-jobs/vietnam)."""

from __future__ import annotations

import logging
from datetime import datetime, timedelta, timezone

import requests

from models import JobPost

logger = logging.getLogger(__name__)

GITHUB_API_BASE = "https://api.github.com/repos"
DEFAULT_HEADERS = {
    "Accept": "application/vnd.github+json",
    "User-Agent": "InternFresherJobBot/2.0",
}


def collect_github_vn_jobs(
    repos: list[str],
    max_age_days: int = 21,
    per_repo_limit: int = 25,
    github_token: str = "",
    timeout_seconds: int = 15,
) -> list[JobPost]:
    """Fetch recent open job issues from Vietnamese IT job repositories on GitHub."""
    if not repos:
        return []

    headers = dict(DEFAULT_HEADERS)
    if github_token.strip():
        headers["Authorization"] = f"Bearer {github_token.strip()}"

    cutoff = datetime.now(timezone.utc) - timedelta(days=max(1, max_age_days))
    posts: list[JobPost] = []

    for repo in repos:
        clean_repo = repo.strip().strip("/")
        if "/" not in clean_repo:
            continue
        url = f"{GITHUB_API_BASE}/{clean_repo}/issues"
        params = {
            "state": "open",
            "sort": "created",
            "direction": "desc",
            "per_page": min(max(per_repo_limit, 1), 50),
        }
        try:
            resp = requests.get(url, headers=headers, params=params, timeout=timeout_seconds)
            resp.raise_for_status()
            items = resp.json()
            if not isinstance(items, list):
                continue

            repo_count = 0
            for item in items:
                if not isinstance(item, dict) or "pull_request" in item:
                    continue
                created_raw = str(item.get("created_at") or "").strip()
                if created_raw:
                    try:
                        created_dt = datetime.fromisoformat(created_raw.replace("Z", "+00:00"))
                        if created_dt < cutoff:
                            continue
                    except ValueError:
                        pass

                title = str(item.get("title") or "").strip()
                html_url = str(item.get("html_url") or "").strip()
                body = str(item.get("body") or "").strip()
                labels = [
                    str(lb.get("name") or "").strip()
                    for lb in (item.get("labels") or [])
                    if isinstance(lb, dict) and lb.get("name")
                ]
                label_prefix = f"Labels: {', '.join(labels)}\n" if labels else ""
                if title and html_url:
                    posts.append(
                        JobPost(
                            title=title,
                            url=html_url,
                            snippet=(label_prefix + body)[:2200],
                            source=f"github:{clean_repo}",
                            published_at=created_raw[:10],
                        )
                    )
                    repo_count += 1
            logger.info("GitHub (%s) fetched %d recent issues", clean_repo, repo_count)
        except (requests.RequestException, ValueError) as exc:
            logger.warning("Failed to fetch GitHub jobs from %s: %s", clean_repo, exc)

    return posts
