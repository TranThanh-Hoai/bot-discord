"""Rule-based keyword filtering for Intern / Fresher IT job postings."""

from __future__ import annotations

import re
from urllib.parse import urlparse

from config import AppConfig
from models import JobPost


def _contains_keyword(text: str, keyword: str) -> bool:
    """Match a keyword safely using alphanumeric boundaries for short tokens."""
    kw = keyword.strip().lower()
    if not kw:
        return False
    escaped = re.escape(kw)
    if len(kw) <= 4 and kw.isascii():
        pattern = rf"(?<![a-z0-9]){escaped}(?![a-z0-9])"
        return re.search(pattern, text) is not None
    return kw in text


def passes_keyword_filter(
    job: JobPost,
    config: AppConfig,
    required_query: str = "",
) -> tuple[bool, str]:
    """Check whether a job passes URL, exclude, level, IT-domain, and optional query rules."""
    parsed = urlparse(job.canonical_url)
    if parsed.netloc.endswith("google.com") and parsed.path == "/goto":
        return False, "invalid_google_goto_url"

    text = job.searchable_text.lower()

    for bad_kw in config.exclude_keywords:
        if _contains_keyword(text, bad_kw):
            return False, f"excluded:{bad_kw}"

    has_level = any(_contains_keyword(text, kw) for kw in config.level_keywords)
    if not has_level:
        return False, "missing_level_keyword"

    has_domain = any(_contains_keyword(text, kw) for kw in config.domain_keywords)
    if not has_domain:
        return False, "missing_domain_keyword"

    if required_query.strip():
        tokens = [t for t in re.split(r"\s+", required_query.strip().lower()) if t]
        if tokens and not all(_contains_keyword(text, tok) for tok in tokens):
            return False, f"missing_query:{required_query.strip()}"

    return True, "ok"
