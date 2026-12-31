"""Context-aware keyword, Vietnam/region location, listing URL, and expiry filtering."""

from __future__ import annotations

import re
from datetime import date, timedelta
from urllib.parse import urlparse

from config import AppConfig
from enricher import extract_deadline_from_text, is_listing_url, parse_flexible_date
from models import JobPost, JobSummary

# Foreign country TLDs and international non-VN job sites
FOREIGN_TLDS = (
    ".in",
    ".co.in",
    ".pk",
    ".bd",
    ".ng",
    ".ke",
    ".za",
    ".co.uk",
    ".uk",
    ".de",
    ".fr",
    ".nl",
    ".pl",
    ".com.au",
    ".au",
    ".ca",
    ".br",
    ".mx",
    ".ph",
    ".my",
    ".co.id",
)

FOREIGN_DOMAINS = (
    "moneycontrol.com",
    "naukri.com",
    "internshala.com",
    "unstop.com",
    "freshersworld.com",
    "foundit.in",
    "shine.com",
    "timesjobs.com",
    "globalsouthopportunities.com",
    "dice.com",
    "ziprecruiter.com",
    "reed.co.uk",
    "seek.com.au",
    "kalibrr.com",
)

FOREIGN_LOCATION_MARKERS = (
    "india",
    "bengaluru",
    "bangalore",
    "hyderabad",
    "pune",
    "mumbai",
    "gurugram",
    "gurgaon",
    "noida",
    "chennai",
    "kolkata",
    "ahmedabad",
    "new delhi",
    "kerala",
    "pakistan",
    "lahore",
    "karachi",
    "islamabad",
    "bangladesh",
    "dhaka",
    "nigeria",
    "lagos",
    "kenya",
    "nairobi",
    "philippines",
    "metro manila",
    "jakarta",
    "kuala lumpur",
    "london, uk",
    "united kingdom",
    "berlin, germany",
    "toronto, canada",
    "united states only",
    "us only",
    "eu only",
)

VIETNAM_GENERAL_MARKERS = (
    "việt nam",
    "viet nam",
    "vietnam",
)

REGION_ALIASES: dict[str, tuple[str, ...]] = {
    "hcm": (
        "hồ chí minh",
        "ho chi minh",
        "tp.hcm",
        "tphcm",
        "tp hcm",
        "hcm",
        "hcmc",
        "sài gòn",
        "sai gon",
        "saigon",
        "thủ đức",
        "thu duc",
        "quận 1",
        "quận 2",
        "quận 3",
        "quận 4",
        "quận 5",
        "quận 6",
        "quận 7",
        "quận 8",
        "quận 9",
        "quận 10",
        "quận 11",
        "quận 12",
        "q1",
        "q2",
        "q3",
        "q4",
        "q5",
        "q7",
        "q10",
        "q11",
        "q12",
        "bình thạnh",
        "binh thanh",
        "tân bình",
        "tan binh",
        "gò vấp",
        "go vap",
        "phú nhuận",
        "phu nhuan",
        "tân phú",
        "tan phu",
        "bình tân",
        "binh tan",
        "nhà bè",
        "bình chánh",
        "hóc môn",
        "củ chi",
        "quang trung",
        "qtsc",
        "khu công nghệ cao",
    ),
    "tay_ninh": (
        "tây ninh",
        "tay ninh",
        "trảng bàng",
        "trang bang",
        "gò dầu",
        "go dau",
        "hòa thành",
        "hoa thanh",
        "mộc bài",
    ),
    "long_an": (
        "long an",
        "tân an",
        "tan an",
        "đức hòa",
        "duc hoa",
        "bến lức",
        "ben luc",
        "cần giuộc",
        "can giuoc",
        "cần đước",
        "can duoc",
        "kiến tường",
    ),
    "hn": (
        "hà nội",
        "ha noi",
        "hanoi",
        "hn",
        "cầu giấy",
        "cau giay",
        "nam từ liêm",
        "nam tu liem",
        "bắc từ liêm",
        "đống đa",
        "dong da",
        "thanh xuân",
        "hoàng mai",
        "ba đình",
        "hà đông",
        "ha dong",
        "hai bà trưng",
        "tây hồ",
        "long biên",
        "duy tân",
        "keangnam",
    ),
    "dn": (
        "đà nẵng",
        "da nang",
        "danang",
        "hải châu",
        "sơn trà",
        "ngũ hành sơn",
    ),
    "other_vn": (
        "hải phòng",
        "hai phong",
        "cần thơ",
        "can tho",
        "thừa thiên huế",
        "tp huế",
        "nha trang",
        "khánh hòa",
        "quy nhơn",
        "bình định",
        "tp vinh",
        "nghệ an",
        "thanh hóa",
        "bắc ninh",
        "hưng yên",
        "hải dương",
        "thái nguyên",
        "quảng ninh",
    ),
}

REMOTE_MARKERS = (
    "remote",
    "work from home",
    "wfh",
    "làm việc từ xa",
    "làm từ xa",
)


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


def is_transient_filter_reason(reason: str) -> bool:
    """Return True if a filter failure depends only on an ad-hoc query (must NOT poison SQLite)."""
    return reason.startswith("missing_query:")


def _normalize_region_code(raw: str) -> str:
    clean = raw.strip().lower().replace("-", "_").replace(" ", "_")
    alias_to_code = {
        "hcm": "hcm",
        "tphcm": "hcm",
        "tp.hcm": "hcm",
        "ho_chi_minh": "hcm",
        "hồ_chí_minh": "hcm",
        "tay_ninh": "tay_ninh",
        "tây_ninh": "tay_ninh",
        "tayninh": "tay_ninh",
        "long_an": "long_an",
        "longan": "long_an",
        "hn": "hn",
        "ha_noi": "hn",
        "hà_nội": "hn",
        "dn": "dn",
        "da_nang": "dn",
        "đà_nẵng": "dn",
    }
    return alias_to_code.get(clean, clean)


def _collect_allowed_markers(config: AppConfig) -> list[str]:
    markers: list[str] = []
    for loc in config.allowed_locations:
        code = _normalize_region_code(loc)
        if code == "remote":
            markers.extend(REMOTE_MARKERS)
        elif code in REGION_ALIASES:
            markers.extend(REGION_ALIASES[code])
        elif loc.strip():
            markers.append(loc.strip().lower())
    if config.allow_remote_vn:
        markers.extend(REMOTE_MARKERS)
    return markers


def _collect_disallowed_vn_markers(config: AppConfig) -> list[tuple[str, str]]:
    allowed_codes = {_normalize_region_code(loc) for loc in config.allowed_locations}
    disallowed: list[tuple[str, str]] = []
    for code, kws in REGION_ALIASES.items():
        if code not in allowed_codes:
            for kw in kws:
                disallowed.append((code, kw))
    return disallowed


def passes_location_filter(job: JobPost, config: AppConfig) -> tuple[bool, str]:
    """Verify the job is not from abroad and does not exclusively target non-allowed provinces."""
    parsed = urlparse(job.canonical_url)
    host = parsed.netloc.lower()
    path = parsed.path.lower()
    text = job.searchable_text.lower()
    loc_hint = (job.location_hint or "").lower()

    allowed_markers = _collect_allowed_markers(config)
    has_allowed_marker = any(_contains_keyword(text, m) for m in allowed_markers)
    has_vn_marker = (
        host.endswith(".vn")
        or "/vn/" in path
        or has_allowed_marker
        or any(_contains_keyword(text, m) for m in VIETNAM_GENERAL_MARKERS)
    )

    if config.vietnam_only:
        if any(host.endswith(d) for d in FOREIGN_DOMAINS):
            return False, f"foreign_domain:{host}"
        if any(host.endswith(tld) for tld in FOREIGN_TLDS) and "/vn/" not in path:
            return False, f"foreign_tld:{host}"
        if not has_vn_marker:
            for f_kw in FOREIGN_LOCATION_MARKERS:
                if _contains_keyword(text, f_kw):
                    return False, f"foreign_location:{f_kw}"

    if not config.allowed_locations:
        return True, "ok"

    disallowed_vn = _collect_disallowed_vn_markers(config)

    # 1. If structured location_hint from JSON-LD is present, check it strictly
    if loc_hint:
        hint_has_allowed = any(_contains_keyword(loc_hint, m) for m in allowed_markers)
        if config.allow_remote_vn and job.work_mode_hint.lower() == "remote":
            hint_has_allowed = True
        if not hint_has_allowed:
            for f_kw in FOREIGN_LOCATION_MARKERS:
                if _contains_keyword(loc_hint, f_kw):
                    return False, f"foreign_location:{f_kw}"
            for code, bad_loc in disallowed_vn:
                if _contains_keyword(loc_hint, bad_loc):
                    return False, f"outside_target_location:{code}"

    # 2. Check full text: if it explicitly names a non-target VN city (e.g. Hà Nội / Đà Nẵng)
    # and does NOT mention any target city (HCM / Tây Ninh / Long An / Remote), reject immediately!
    if not has_allowed_marker:
        for code, bad_loc in disallowed_vn:
            if _contains_keyword(text, bad_loc):
                return False, f"outside_target_location:{code}"

    return True, "ok"


def passes_summary_location_check(summary: JobSummary, config: AppConfig) -> tuple[bool, str]:
    """Final location guard on AI/fallback extracted location & work_mode."""
    loc_text = f"{summary.location} {summary.work_mode}".strip().lower()
    if not loc_text:
        return True, "ok"

    if config.vietnam_only:
        has_vn = any(_contains_keyword(loc_text, m) for m in VIETNAM_GENERAL_MARKERS)
        for region_kws in REGION_ALIASES.values():
            if any(_contains_keyword(loc_text, m) for m in region_kws):
                has_vn = True
                break
        if not has_vn:
            for f_kw in FOREIGN_LOCATION_MARKERS:
                if _contains_keyword(loc_text, f_kw):
                    return False, f"foreign_location:{f_kw}"

    if not config.allowed_locations:
        return True, "ok"

    unknown_locs = {"chưa rõ", "chua ro", "xem trong link", "việt nam", "viet nam", "vietnam", "toàn quốc"}
    if summary.location.strip().lower() in unknown_locs:
        return True, "ok"

    allowed_markers = _collect_allowed_markers(config)
    if any(_contains_keyword(loc_text, m) for m in allowed_markers):
        return True, "ok"

    for code, bad_loc in _collect_disallowed_vn_markers(config):
        if _contains_keyword(loc_text, bad_loc):
            return False, f"outside_target_location:{code}"

    return True, "ok"


def is_job_expired(
    job: JobPost,
    today: date | None = None,
    max_age_days: int = 45,
) -> tuple[bool, str]:
    """Check whether a job post's deadline has passed or its publish date is too old."""
    ref_today = today or date.today()

    deadline_raw = job.deadline or extract_deadline_from_text(job.searchable_text)
    if deadline_raw:
        dl_date = parse_flexible_date(deadline_raw)
        if dl_date and dl_date < ref_today:
            return True, f"expired_deadline:{dl_date.isoformat()}"

    if job.published_at:
        pub_date = parse_flexible_date(job.published_at)
        if pub_date and max_age_days > 0:
            if pub_date < (ref_today - timedelta(days=max_age_days)):
                return True, f"expired_published_at:{pub_date.isoformat()}"

    years_in_title = [int(y) for y in re.findall(r"\b(20[12]\d)\b", job.title)]
    if years_in_title and max(years_in_title) <= ref_today.year - 2:
        return True, f"expired_year_in_title:{max(years_in_title)}"

    return False, ""


def passes_keyword_filter(
    job: JobPost,
    config: AppConfig,
    required_query: str = "",
    today: date | None = None,
) -> tuple[bool, str]:
    """Check whether a job passes URL, listing, expiry, region/VN location, level, domain, and query rules."""
    parsed = urlparse(job.canonical_url)
    if parsed.netloc.endswith("google.com") and parsed.path == "/goto":
        return False, "invalid_google_goto_url"

    if is_listing_url(job.canonical_url, job.title):
        return False, "listing_url"

    expired, exp_reason = is_job_expired(
        job,
        today=today,
        max_age_days=config.max_job_age_days,
    )
    if expired:
        return False, exp_reason

    loc_ok, loc_reason = passes_location_filter(job, config)
    if not loc_ok:
        return False, loc_reason

    title_lower = job.title.lower()
    text = job.searchable_text.lower()

    title_has_entry_level = any(_contains_keyword(title_lower, kw) for kw in config.level_keywords)
    if not title_has_entry_level:
        for sr_kw in config.senior_title_keywords:
            if _contains_keyword(title_lower, sr_kw):
                return False, f"senior_only_title:{sr_kw}"

    for bad_kw in config.exclude_keywords:
        if _contains_keyword(text, bad_kw):
            return False, f"excluded:{bad_kw}"

    has_level = title_has_entry_level or any(
        _contains_keyword(text, kw) for kw in config.level_keywords
    )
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
