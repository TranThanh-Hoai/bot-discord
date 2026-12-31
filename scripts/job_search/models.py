"""Data models, URL normalization, and cross-platform deduplication utilities."""

from __future__ import annotations

import hashlib
import re
import unicodedata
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
    "source",
}

UNKNOWN_PLACEHOLDERS = {
    "",
    "chưa rõ",
    "chua ro",
    "xem trong link",
    "không rõ",
    "khong ro",
    "unknown",
    "n/a",
    "none",
}

COMPANY_NOISE_TOKENS = {
    "cong",
    "ty",
    "tnhh",
    "co",
    "phan",
    "cp",
    "mtv",
    "jsc",
    "ltd",
    "limited",
    "company",
    "corporation",
    "corp",
    "inc",
    "group",
    "vietnam",
    "viet",
    "nam",
    "vn",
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


def _strip_accents(text: str) -> str:
    replaced = text.replace("đ", "d").replace("Đ", "D")
    nfkd = unicodedata.normalize("NFKD", replaced)
    return "".join(ch for ch in nfkd if not unicodedata.combining(ch))


def _normalize_city(location: str) -> str:
    ascii_loc = _strip_accents(location.lower()).strip()
    if not ascii_loc or ascii_loc in UNKNOWN_PLACEHOLDERS:
        return ""
    if any(k in ascii_loc for k in ("ho chi minh", "hcm", "sai gon", "tp.hcm", "tphcm", "thu duc")):
        return "hcm"
    if any(k in ascii_loc for k in ("tay ninh", "long an", "duc hoa", "ben luc", "tan an", "trang bang")):
        return "tayninh"
    if any(k in ascii_loc for k in ("ha noi", "hanoi", "hn")):
        return "hn"
    if any(k in ascii_loc for k in ("da nang", "danang")):
        return "dn"
    if "remote" in ascii_loc:
        return "remote"
    tokens = re.findall(r"[a-z0-9]+", ascii_loc)
    return "-".join(tokens[:3])


def compute_job_fingerprint(company: str, role: str, location: str = "") -> str:
    """Compute a soft cross-platform deduplication fingerprint when company & role are known."""
    comp_clean = company.strip().lower()
    if comp_clean in UNKNOWN_PLACEHOLDERS:
        return ""
    comp_ascii = _strip_accents(comp_clean)
    if comp_ascii in UNKNOWN_PLACEHOLDERS:
        return ""

    comp_tokens = [
        tok
        for tok in re.findall(r"[a-z0-9]+", comp_ascii)
        if tok not in COMPANY_NOISE_TOKENS
    ]
    if not comp_tokens:
        return ""

    role_ascii = _strip_accents(role.lower())
    role_ascii = (
        role_ascii.replace("back-end", "backend")
        .replace("front-end", "frontend")
        .replace("full-stack", "fullstack")
        .replace("thuc tap sinh", "intern")
        .replace("thuc tap", "intern")
        .replace("tts", "intern")
        .replace("lap trinh vien", "developer")
    )
    role_tokens = [
        "developer" if t == "dev" else ("golang" if t == "go" else t)
        for t in re.findall(r"[a-z0-9#\+]+", role_ascii)
        if t not in {"tuyen", "dung", "vi", "tri", "nhan", "vien", "it"}
    ]
    if not role_tokens:
        return ""

    city = _normalize_city(location)
    key = f"{'-'.join(comp_tokens[:5])}|{'-'.join(sorted(set(role_tokens[:7])))}|{city}"
    return hashlib.sha256(key.encode("utf-8")).hexdigest()[:24]


@dataclass
class JobPost:
    """Normalized job posting collected from RSS, GitHub, or Search API."""

    title: str
    url: str
    snippet: str
    source: str
    published_at: str = ""
    query: str = ""
    full_text: str = ""
    company_hint: str = ""
    location_hint: str = ""
    salary_hint: str = ""
    work_mode_hint: str = ""
    deadline: str = ""

    @property
    def canonical_url(self) -> str:
        return canonicalize_url(self.url)

    @property
    def url_hash(self) -> str:
        return compute_url_hash(self.url)

    @property
    def short_id(self) -> str:
        return self.url_hash[:12]

    @property
    def best_description(self) -> str:
        if self.full_text and len(self.full_text) > len(self.snippet):
            return self.full_text
        return self.snippet

    @property
    def searchable_text(self) -> str:
        parts = [
            self.title,
            self.company_hint,
            self.location_hint,
            self.snippet,
            self.full_text,
        ]
        return "\n".join(p for p in parts if p).strip()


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
    salary: str = ""
    work_mode: str = ""
    deadline: str = ""
    reason: str = ""
    score: int = 5
    used_ai: bool = False
    ai_failed: bool = False
