"""JD page enricher: detects listing pages and extracts JSON-LD JobPosting & HTML details."""

from __future__ import annotations

import json
import logging
import re
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import date, datetime
from urllib.parse import urlparse

import requests
from bs4 import BeautifulSoup

from models import JobPost

logger = logging.getLogger(__name__)

ENRICH_HEADERS = {
    "User-Agent": (
        "Mozilla/5.0 (Windows NT 10.0; Win64; x64) "
        "AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
    ),
    "Accept-Language": "vi-VN,vi;q=0.9,en-US;q=0.8,en;q=0.7",
}

SKIP_ENRICH_DOMAINS = (
    "facebook.com",
    "fb.com",
    "threads.net",
)

# Patterns matching category/tag/search-result pages rather than a single job posting.
LISTING_URL_PATTERNS = [
    re.compile(r"linkedin\.com/jobs/(?:search|collections|directory)(?:/|$|\?)", re.I),
    re.compile(r"topdev\.vn/(?:viec-lam-it|it-jobs|top-cong-ty)(?:/[^/]+)?/?$", re.I),
    re.compile(r"itviec\.com/it-jobs/?$", re.I),
    re.compile(r"topcv\.vn/(?:tim-viec-lam|viec-lam-it|viec-lam-thuc-tap)", re.I),
    re.compile(r"glints\.com/vn/opportunities/jobs/explore", re.I),
    re.compile(r"careerviet\.vn/viec-lam/(?:cntt|tat-ca|thuc-tap)[^/]*\.html$", re.I),
    re.compile(r"ybox\.vn/tuyen-dung/?$", re.I),
    re.compile(r"facebook\.com/groups/[^/]+/?$", re.I),
    re.compile(r"viblo\.asia/jobs/?$", re.I),
]

LISTING_TITLE_PATTERNS = [
    re.compile(r"^(?:top\s+)?\d+\+?\s*(?:việc làm|tin tuyển dụng|công việc|it jobs)\b", re.I),
    re.compile(r"^tuyển dụng\s+\d+\+?\s+việc làm\b", re.I),
    re.compile(r"^danh sách\s+(?:việc làm|tin tuyển dụng)\b", re.I),
    re.compile(r"^tìm việc làm\b.*(?:mới nhất|lương cao)", re.I),
]

DEADLINE_TEXT_PATTERNS = [
    re.compile(
        r"(?:hạn nộp(?:\s+hồ sơ)?|deadline|hạn cuối|hạn ứng tuyển|apply before)\s*[:\-]?\s*"
        r"(\d{1,2}[/\-\.]\d{1,2}[/\-\.]20\d{2})",
        re.I,
    ),
]


def is_listing_url(url: str, title: str = "") -> bool:
    """Return True if the URL or title represents a job category/search listing page."""
    clean_url = url.strip()
    parsed = urlparse(clean_url)
    host = parsed.netloc.lower()
    path = parsed.path.rstrip("/")

    # On ITviec, single job URLs under /it-jobs/<slug>-<4digits> end with a 4-digit code;
    # tag pages like /it-jobs/python-ha-noi or /it-jobs/intern do not.
    if host.endswith("itviec.com") and path.startswith("/it-jobs/"):
        slug = path.removeprefix("/it-jobs/")
        if "/" not in slug and not re.search(r"-\d{3,6}$", slug):
            return True

    for pattern in LISTING_URL_PATTERNS:
        if pattern.search(clean_url):
            return True

    clean_title = title.strip()
    for pattern in LISTING_TITLE_PATTERNS:
        if pattern.search(clean_title):
            return True

    return False


def parse_flexible_date(raw: str) -> date | None:
    """Parse common ISO or Vietnamese DD/MM/YYYY dates into a date object."""
    text = (raw or "").strip()
    if not text:
        return None

    iso_candidate = text[:10]
    for fmt in ("%Y-%m-%d", "%d/%m/%Y", "%d-%m-%Y", "%d.%m.%Y", "%Y/%m/%d"):
        try:
            return datetime.strptime(iso_candidate if len(iso_candidate) == 10 and fmt.startswith("%Y") else text.split()[0].rstrip(","), fmt).date()
        except ValueError:
            continue

    m = re.search(r"(\d{4})-(\d{2})-(\d{2})", text)
    if m:
        try:
            return date(int(m.group(1)), int(m.group(2)), int(m.group(3)))
        except ValueError:
            pass

    m_vn = re.search(r"\b(\d{1,2})[/\-\.](\d{1,2})[/\-\.](20\d{2})\b", text)
    if m_vn:
        try:
            return date(int(m_vn.group(3)), int(m_vn.group(2)), int(m_vn.group(1)))
        except ValueError:
            pass
    return None


def extract_deadline_from_text(text: str) -> str:
    """Extract an explicit DD/MM/YYYY deadline mentioned in Vietnamese/English JD text."""
    for pat in DEADLINE_TEXT_PATTERNS:
        match = pat.search(text or "")
        if match:
            parsed = parse_flexible_date(match.group(1))
            if parsed:
                return parsed.isoformat()
    return ""


def _clean_html_fragment(raw: str) -> str:
    if not raw:
        return ""
    soup = BeautifulSoup(raw, "html.parser")
    return " ".join(soup.get_text(" ", strip=True).split())


def _iter_jsonld_objects(data: object):
    if isinstance(data, dict):
        yield data
        graph = data.get("@graph")
        if isinstance(graph, list):
            for item in graph:
                yield from _iter_jsonld_objects(item)
    elif isinstance(data, list):
        for item in data:
            yield from _iter_jsonld_objects(item)


def _format_salary_jsonld(base_salary: object) -> str:
    if not isinstance(base_salary, dict):
        return str(base_salary).strip() if isinstance(base_salary, str) else ""
    currency = str(base_salary.get("currency") or "").strip()
    val = base_salary.get("value")
    if isinstance(val, dict):
        min_v = val.get("minValue")
        max_v = val.get("maxValue")
        unit = str(val.get("unitText") or "").strip()
        if min_v and max_v:
            return f"{min_v} - {max_v} {currency} {unit}".strip()
        if min_v or max_v:
            return f"{min_v or max_v} {currency} {unit}".strip()
    elif val is not None:
        return f"{val} {currency}".strip()
    return ""


def _extract_location_jsonld(obj: dict) -> tuple[str, str]:
    loc_type = str(obj.get("jobLocationType") or "").upper()
    work_mode = "Remote" if "TELECOMMUTE" in loc_type else ""

    raw_loc = obj.get("jobLocation")
    locs = raw_loc if isinstance(raw_loc, list) else ([raw_loc] if raw_loc else [])
    cities: list[str] = []
    for loc in locs:
        if not isinstance(loc, dict):
            continue
        addr = loc.get("address")
        if isinstance(addr, dict):
            for key in ("addressLocality", "addressRegion"):
                val = str(addr.get(key) or "").strip()
                if val and val not in cities:
                    cities.append(val)
        elif isinstance(addr, str) and addr.strip():
            cities.append(addr.strip())
    return ", ".join(cities[:3]), work_mode


def parse_jd_html(html: str) -> dict[str, str]:
    """Extract structured JobPosting metadata and clean main text from a JD HTML page."""
    soup = BeautifulSoup(html, "html.parser")
    extracted: dict[str, str] = {}

    # 1. Try schema.org/JobPosting JSON-LD first (highest signal, clean structure)
    for script in soup.find_all("script", attrs={"type": re.compile(r"ld\+json", re.I)}):
        raw_json = (script.string or script.get_text() or "").strip()
        if not raw_json:
            continue
        try:
            parsed = json.loads(raw_json, strict=False)
        except json.JSONDecodeError:
            continue

        for obj in _iter_jsonld_objects(parsed):
            obj_type = obj.get("@type")
            types = [str(t).lower() for t in obj_type] if isinstance(obj_type, list) else [str(obj_type or "").lower()]
            if "jobposting" not in types:
                continue

            org = obj.get("hiringOrganization")
            if isinstance(org, dict) and org.get("name"):
                extracted["company"] = str(org["name"]).strip()
            elif isinstance(org, str) and org.strip():
                extracted["company"] = org.strip()

            location, work_mode = _extract_location_jsonld(obj)
            if location:
                extracted["location"] = location
            if work_mode:
                extracted["work_mode"] = work_mode

            if obj.get("datePosted"):
                extracted["published_at"] = str(obj["datePosted"]).strip()
            if obj.get("validThrough"):
                extracted["deadline"] = str(obj["validThrough"]).strip()

            salary = _format_salary_jsonld(obj.get("baseSalary") or obj.get("estimatedSalary"))
            if salary:
                extracted["salary"] = salary

            desc_parts = []
            for field_name in ("description", "qualifications", "skills", "experienceRequirements", "jobBenefits"):
                val = obj.get(field_name)
                if isinstance(val, str) and val.strip():
                    desc_parts.append(_clean_html_fragment(val))
                elif isinstance(val, list):
                    desc_parts.append(", ".join(_clean_html_fragment(str(x)) for x in val if x))
            if desc_parts:
                extracted["body_text"] = "\n".join(p for p in desc_parts if p)[:2400]
            break
        if extracted.get("body_text"):
            break

    # 2. Fallback / supplement with OpenGraph & main content container
    if not extracted.get("body_text"):
        meta_desc = ""
        for attrs in ({"property": "og:description"}, {"name": "description"}):
            tag = soup.find("meta", attrs=attrs)
            if tag and tag.get("content"):
                meta_desc = str(tag["content"]).strip()
                break

        for noisy in soup(["script", "style", "noscript", "header", "footer", "nav", "svg"]):
            noisy.decompose()

        container = (
            soup.select_one("[class*='job-description']")
            or soup.select_one("[class*='job-detail']")
            or soup.select_one("[id*='job-detail']")
            or soup.find("article")
            or soup.find("main")
            or soup.body
        )
        body_text = " ".join(container.get_text(" ", strip=True).split()) if container else ""
        combined = f"{meta_desc}\n{body_text}".strip()
        if combined:
            extracted["body_text"] = combined[:2200]

    if not extracted.get("deadline") and extracted.get("body_text"):
        dl = extract_deadline_from_text(extracted["body_text"])
        if dl:
            extracted["deadline"] = dl

    return extracted


def enrich_single_job(job: JobPost, timeout_seconds: int = 8) -> JobPost:
    """Fetch target JD page and merge extracted metadata into a copy/in-place JobPost."""
    host = urlparse(job.canonical_url).netloc.lower()
    if any(host.endswith(d) for d in SKIP_ENRICH_DOMAINS):
        if not job.deadline:
            job.deadline = extract_deadline_from_text(job.searchable_text)
        return job

    # If the source already supplied rich markdown (e.g., GitHub Issues > 600 chars), skip HTTP fetch
    if len(job.snippet) >= 600:
        if not job.deadline:
            job.deadline = extract_deadline_from_text(job.searchable_text)
        return job

    try:
        resp = requests.get(
            job.canonical_url,
            headers=ENRICH_HEADERS,
            timeout=min(max(timeout_seconds, 4), 10),
            allow_redirects=True,
        )
        if resp.status_code >= 400:
            return job
        content_type = (resp.headers.get("Content-Type") or "").lower()
        if "html" not in content_type and "xml" not in content_type and content_type != "":
            return job

        info = parse_jd_html(resp.text[:250_000])
        if info.get("company") and not job.company_hint:
            job.company_hint = info["company"]
        if info.get("location") and not job.location_hint:
            job.location_hint = info["location"]
        if info.get("work_mode") and not job.work_mode_hint:
            job.work_mode_hint = info["work_mode"]
        if info.get("salary") and not job.salary_hint:
            job.salary_hint = info["salary"]
        if info.get("published_at") and not job.published_at:
            job.published_at = info["published_at"]
        if info.get("deadline") and not job.deadline:
            job.deadline = info["deadline"]
        if info.get("body_text") and len(info["body_text"]) > len(job.snippet):
            job.full_text = info["body_text"]
    except requests.RequestException as exc:
        logger.debug("JD enrich skipped for %s: %s", job.canonical_url, exc)

    if not job.deadline:
        job.deadline = extract_deadline_from_text(job.searchable_text)
    return job


def enrich_jobs_parallel(
    jobs: list[JobPost],
    timeout_seconds: int = 8,
    max_workers: int = 6,
) -> list[JobPost]:
    """Enrich multiple candidate JobPosts concurrently while preserving original order."""
    if not jobs:
        return []
    workers = max(1, min(max_workers, len(jobs)))
    if workers == 1:
        return [enrich_single_job(j, timeout_seconds=timeout_seconds) for j in jobs]

    enriched = list(jobs)
    with ThreadPoolExecutor(max_workers=workers) as pool:
        future_to_idx = {
            pool.submit(enrich_single_job, job, timeout_seconds): idx
            for idx, job in enumerate(jobs)
        }
        for future in as_completed(future_to_idx):
            idx = future_to_idx[future]
            try:
                enriched[idx] = future.result()
            except Exception as exc:  # pragma: no cover - defensive guard
                logger.debug("Unexpected enrich error on item %d: %s", idx, exc)
    return enriched
