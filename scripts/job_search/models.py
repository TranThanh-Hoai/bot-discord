"""Data models and URL normalization utilities."""

from __future__ import annotations

import hashlib
from dataclasses import dataclass, field
from urllib.parse import parse_qs, urlencode, urlparse, urlunparse

TRACKING_QUERY_PARAMS = {
    "utm_source",
    "utm_medium",
    "utm_campaign",
    "utm_term",
    "utm_content",
    "fbclid",
    "gclid",
    "ref",
    "refId",
    "trackingId",
    "trk",
}


def unwrap_google_redirect(url: str) -> str:
    """Extract target URL if wrapped inside a google.com/url redirect link."""
    parsed = urlparse(url.strip())
    if parsed.netloc.endswith("google.com") and parsed.path == "/url":
        params = parse_qs(parsed.query)
        for key in ("url", "q"):
            if key in params and params[key]:
                return params[key][0].strip()
    return url.strip()


def canonicalize_url(url: str) -> str:
    """Normalize a URL by unwrapping redirects and stripping tracking query parameters."""
    unwrapped = unwrap_google_redirect(url)
    parsed = urlparse(unwrapped)
    scheme = (parsed.scheme or "https").lower()
    netloc = parsed.netloc.lower()
    path = parsed.path.rstrip("/") or "/"

    query_items = parse_qs(parsed.query, keep_blank_values=False)
    cleaned_params = {
        k: v for k, v in sorted(query_items.items()) if k not in TRACKING_QUERY_PARAMS
    }
    cleaned_query = urlencode(cleaned_params, doseq=True)

    return urlunparse((scheme, netloc, path, "", cleaned_query, ""))


def compute_url_hash(url: str) -> str:
    """Return a deterministic SHA-256 hex digest for a canonicalized URL."""
    canonical = canonicalize_url(url)
    return hashlib.sha256(canonical.encode("utf-8")).hexdigest()


@dataclass
class JobPost:
    """Normalized job posting collected from RSS or Search API."""

    title: str
    url: str
    snippet: str
    source: str
    published_at: str = ""
    query: str = ""

    @property
    def canonical_url(self) -> str:
        return canonicalize_url(self.url)

    @property
    def url_hash(self) -> str:
        return compute_url_hash(self.url)

    @property
    def searchable_text(self) -> str:
        return f"{self.title}\n{self.snippet}".strip()


@dataclass
class JobSummary:
    """Structured AI or fallback summary of a job posting."""

    is_relevant: bool
    role: str
    company: str
    level: str
    location: str
    tech_stack: list[str] = field(default_factory=list)
    requirements: str = ""
    benefits: str = ""
    reason: str = ""
    score: int = 5
    used_ai: bool = False
