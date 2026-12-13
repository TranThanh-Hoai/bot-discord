"""AI job summarization using Gemini or OpenAI REST APIs, with rule-based fallback."""

from __future__ import annotations

import json
import logging
import re
import time

import requests

from config import AppConfig
from models import JobPost, JobSummary

logger = logging.getLogger(__name__)

PROMPT_TEMPLATE = """Bạn là trợ lý tuyển dụng IT. Hãy phân tích tin tuyển dụng dưới đây cho ứng viên có hồ sơ:
"{profile}"

Trả về DUY NHẤT một JSON object hợp lệ với các trường:
{{
  "is_relevant": true/false (CHỈ true khi đây là tin DOANH NGHIỆP/HR đang tuyển dụng vị trí Intern/Fresher IT thật; false nếu là bài ứng viên tự đăng tìm việc, bài hỏi đáp/góp ý/sửa CV, link group tổng hợp, bài blog chia sẻ lộ trình/kinh nghiệm/khóa học, hoặc Senior/Middle đòi >= 2 năm kinh nghiệm),
  "reason": "Lý do ngắn gọn (bằng tiếng Việt)",
  "role": "Tên vị trí ngắn gọn",
  "company": "Tên công ty (hoặc 'Chưa rõ')",
  "level": "Intern | Fresher | Junior | Khác",
  "location": "Địa điểm (hoặc 'Chưa rõ')",
  "tech_stack": ["Python", "SQL", "..."],
  "requirements": "Tóm tắt yêu cầu chính trong 1-2 câu tiếng Việt",
  "benefits": "Quyền lợi/lương/hình thức làm việc nếu có (hoặc 'Chưa đề cập')",
  "score": 1-10 (độ phù hợp với hồ sơ ứng viên)
}}

--- TIN TUYỂN DỤNG ---
Tiêu đề: {title}
Nguồn: {source}
URL: {url}
Nội dung:
{snippet}
"""

BATCH_PROMPT_TEMPLATE = """Bạn là trợ lý tuyển dụng IT. Hãy phân tích danh sách {count} tin tuyển dụng dưới đây cho ứng viên có hồ sơ:
"{profile}"

Trả về DUY NHẤT một JSON object hợp lệ có dạng:
{{
  "items": [
    {{
      "index": 0,
      "is_relevant": true/false (CHỈ true khi đây là tin DOANH NGHIỆP/HR đang tuyển dụng vị trí Intern/Fresher IT thật; false nếu là bài ứng viên tự đăng tìm việc, bài hỏi đáp/góp ý/sửa CV, link group tổng hợp, blog chia sẻ kinh nghiệm/khóa học, hoặc Senior/Middle đòi >= 2 năm kinh nghiệm),
      "reason": "Lý do ngắn gọn (tiếng Việt)",
      "role": "Tên vị trí ngắn gọn",
      "company": "Tên công ty (hoặc 'Chưa rõ')",
      "level": "Intern | Fresher | Junior | Khác",
      "location": "Địa điểm (hoặc 'Chưa rõ')",
      "tech_stack": ["Python", "SQL"],
      "requirements": "Tóm tắt yêu cầu chính trong 1-2 câu tiếng Việt",
      "benefits": "Quyền lợi/lương/hình thức làm việc nếu có (hoặc 'Chưa đề cập')",
      "score": 1-10
    }}
  ]
}}

--- DANH SÁCH TIN ---
{jobs_block}
"""


def resolve_ai_provider(config: AppConfig) -> str:
    """Resolve which AI provider to use based on config and available API keys."""
    if config.ai_provider in {"none", "off", "disabled"}:
        return "none"
    if config.ai_provider in {"gemini", "openai"}:
        return config.ai_provider
    if config.gemini_api_key:
        return "gemini"
    if config.openai_api_key:
        return "openai"
    return "none"


def _strip_json_fences(raw_text: str) -> str:
    cleaned = raw_text.strip()
    fence_match = re.match(
        r"^```(?:json)?\s*(.*?)\s*```$",
        cleaned,
        flags=re.DOTALL | re.IGNORECASE,
    )
    if fence_match:
        return fence_match.group(1).strip()
    return cleaned


def _summary_from_dict(data: dict, fallback: JobSummary) -> JobSummary:
    raw_stack = data.get("tech_stack") or []
    tech_stack = [str(x).strip() for x in raw_stack if str(x).strip()][:8]
    try:
        score = int(data.get("score", fallback.score))
    except (TypeError, ValueError):
        score = fallback.score
    score = max(1, min(10, score))

    return JobSummary(
        is_relevant=bool(data.get("is_relevant", True)),
        role=str(data.get("role") or fallback.role).strip(),
        company=str(data.get("company") or fallback.company).strip(),
        level=str(data.get("level") or fallback.level).strip(),
        location=str(data.get("location") or fallback.location).strip(),
        tech_stack=tech_stack or fallback.tech_stack,
        requirements=str(data.get("requirements") or fallback.requirements).strip(),
        benefits=str(data.get("benefits") or fallback.benefits).strip(),
        reason=str(data.get("reason") or "").strip(),
        score=score,
        used_ai=True,
    )


def _parse_ai_json(raw_text: str, fallback: JobSummary) -> JobSummary:
    data = json.loads(_strip_json_fences(raw_text))
    return _summary_from_dict(data, fallback)


def build_fallback_summary(job: JobPost, config: AppConfig) -> JobSummary:
    """Generate a deterministic summary when no AI key is configured or API fails."""
    text_lower = job.searchable_text.lower()
    if "intern" in text_lower or "thực tập" in text_lower or "thuc tap" in text_lower:
        level = "Intern"
    elif "fresher" in text_lower:
        level = "Fresher"
    else:
        level = "Entry / IT"

    skip_tokens = {
        "it",
        "software",
        "developer",
        "dev",
        "công nghệ phần mềm",
        "cong nghe phan mem",
        "lập trình",
        "lap trinh",
    }
    detected_stack = [
        kw
        for kw in config.domain_keywords
        if kw not in skip_tokens
        and re.search(rf"(?<![a-z0-9]){re.escape(kw.lower())}(?![a-z0-9])", text_lower)
    ][:6]

    snippet = job.snippet[:280].strip()
    if len(job.snippet) > 280:
        snippet += "..."

    return JobSummary(
        is_relevant=True,
        role=job.title[:120],
        company="Xem trong link",
        level=level,
        location="Xem trong link",
        tech_stack=detected_stack,
        requirements=snippet or "Không có đoạn trích mô tả.",
        benefits="Xem chi tiết tại link ứng tuyển",
        reason="Tóm tắt tự động (không dùng AI)",
        score=6,
        used_ai=False,
    )


_DISCOVERED_GEMINI_MODEL: str = ""


def _post_gemini_generate(model: str, prompt: str, config: AppConfig) -> requests.Response:
    url = (
        f"https://generativelanguage.googleapis.com/v1beta/models/"
        f"{model}:generateContent"
    )
    payload = {
        "contents": [{"parts": [{"text": prompt}]}],
        "generationConfig": {
            "temperature": 0.2,
            "responseMimeType": "application/json",
        },
    }
    return requests.post(
        url,
        headers={
            "x-goog-api-key": config.gemini_api_key,
            "Content-Type": "application/json",
        },
        json=payload,
        timeout=config.request_timeout_seconds,
    )


def _list_gemini_flash_models(config: AppConfig) -> list[str]:
    """Query Gemini /v1beta/models and return Flash models ordered by preference."""
    resp = requests.get(
        "https://generativelanguage.googleapis.com/v1beta/models",
        headers={"x-goog-api-key": config.gemini_api_key},
        timeout=config.request_timeout_seconds,
    )
    resp.raise_for_status()
    models = resp.json().get("models") or []

    candidates: list[str] = []
    excluded_tags = ("tts", "image", "audio", "robotics", "computer-use", "embedding")
    for item in models:
        raw_name = str(item.get("name") or "")
        model_id = raw_name.removeprefix("models/")
        methods = item.get("supportedGenerationMethods") or []
        lower_id = model_id.lower()
        if "generateContent" not in methods:
            continue
        if "flash" not in lower_id:
            continue
        if any(tag in lower_id for tag in excluded_tags):
            continue
        candidates.append(model_id)

    if not candidates:
        raise ValueError("No suitable Gemini Flash model found for this API key")

    non_lite = sorted([m for m in candidates if "lite" not in m.lower() and m != "gemini-flash-latest"], reverse=True)
    lite = sorted([m for m in candidates if "lite" in m.lower()], reverse=True)
    ordered = []
    if "gemini-flash-latest" in candidates:
        ordered.append("gemini-flash-latest")
    ordered.extend(non_lite)
    ordered.extend(lite)
    return ordered


def _extract_gemini_error(resp: requests.Response) -> str:
    try:
        data = resp.json()
        msg = data.get("error", {}).get("message")
        if msg:
            return str(msg).splitlines()[0][:220]
    except ValueError:
        pass
    return f"HTTP {resp.status_code}"


def _call_gemini(prompt: str, config: AppConfig) -> str:
    global _DISCOVERED_GEMINI_MODEL
    primary = _DISCOVERED_GEMINI_MODEL or config.gemini_model
    resp = _post_gemini_generate(primary, prompt, config)

    if resp.status_code in (404, 429):
        first_err = _extract_gemini_error(resp)
        try:
            candidates = _list_gemini_flash_models(config)
        except requests.RequestException:
            candidates = []

        # Try alternate Flash/Flash-Lite models when primary hits 404 or 429 quota limits
        for candidate in candidates:
            if candidate == primary:
                continue
            alt_resp = _post_gemini_generate(candidate, prompt, config)
            if alt_resp.status_code < 400:
                logger.info("Gemini switched from %s (%s) to %s", primary, first_err, candidate)
                _DISCOVERED_GEMINI_MODEL = candidate
                resp = alt_resp
                break
        else:
            if resp.status_code == 429:
                logger.warning("Gemini 429 on %s: %s", primary, first_err)
                time.sleep(3.0)
                resp = _post_gemini_generate(primary, prompt, config)

    if isinstance(resp.status_code, int) and resp.status_code >= 400:
        detail = _extract_gemini_error(resp)
        raise requests.HTTPError(f"{resp.status_code} ({detail})", response=resp)
    resp.raise_for_status()

    data = resp.json()
    candidates = data.get("candidates") or []
    parts = candidates[0]["content"]["parts"]
    return "".join(part.get("text", "") for part in parts)


def _call_openai(prompt: str, config: AppConfig) -> str:
    url = "https://api.openai.com/v1/chat/completions"
    payload = {
        "model": config.openai_model,
        "temperature": 0.2,
        "response_format": {"type": "json_object"},
        "messages": [
            {"role": "system", "content": "Bạn trả về JSON chuẩn theo đúng schema được yêu cầu."},
            {"role": "user", "content": prompt},
        ],
    }
    resp = requests.post(
        url,
        headers={
            "Authorization": f"Bearer {config.openai_api_key}",
            "Content-Type": "application/json",
        },
        json=payload,
        timeout=config.request_timeout_seconds,
    )
    resp.raise_for_status()
    data = resp.json()
    return data["choices"][0]["message"]["content"]


def summarize_job(job: JobPost, config: AppConfig) -> JobSummary:
    """Summarize and evaluate a job post using AI, falling back cleanly on error."""
    fallback = build_fallback_summary(job, config)
    provider = resolve_ai_provider(config)
    if provider == "none":
        return fallback

    prompt = PROMPT_TEMPLATE.format(
        profile=config.candidate_profile,
        title=job.title,
        source=job.source,
        url=job.canonical_url,
        snippet=job.snippet[:2000] or "(Không có mô tả chi tiết)",
    )

    try:
        if provider == "gemini":
            raw_text = _call_gemini(prompt, config)
        elif provider == "openai":
            raw_text = _call_openai(prompt, config)
        else:
            return fallback
        return _parse_ai_json(raw_text, fallback)
    except (requests.RequestException, KeyError, IndexError, ValueError, json.JSONDecodeError) as exc:
        logger.warning("AI summarization (%s) failed, using fallback: %s", provider, exc)
        return fallback


def summarize_jobs_batch(
    jobs: list[JobPost],
    config: AppConfig,
    batch_size: int = 10,
) -> list[JobSummary]:
    """Summarize multiple jobs in batches to cut latency and avoid AI rate limits."""
    if not jobs:
        return []

    fallbacks = [build_fallback_summary(job, config) for job in jobs]
    provider = resolve_ai_provider(config)
    if provider == "none":
        return fallbacks

    results = list(fallbacks)
    safe_batch = max(1, batch_size)

    for start in range(0, len(jobs), safe_batch):
        chunk = jobs[start : start + safe_batch]
        chunk_fallbacks = fallbacks[start : start + safe_batch]

        if len(chunk) == 1:
            results[start] = summarize_job(chunk[0], config)
            continue

        blocks = []
        for idx, job in enumerate(chunk):
            snippet = (job.snippet[:500] or "(Không có mô tả)").replace("\n", " ")
            blocks.append(
                f"[{idx}] Tiêu đề: {job.title}\nNguồn: {job.source}\nURL: {job.canonical_url}\nNội dung: {snippet}"
            )

        prompt = BATCH_PROMPT_TEMPLATE.format(
            count=len(chunk),
            profile=config.candidate_profile,
            jobs_block="\n\n".join(blocks),
        )

        try:
            if provider == "gemini":
                raw_text = _call_gemini(prompt, config)
            elif provider == "openai":
                raw_text = _call_openai(prompt, config)
            else:
                continue

            parsed = json.loads(_strip_json_fences(raw_text))
            items = parsed.get("items") if isinstance(parsed, dict) else parsed
            if not isinstance(items, list):
                raise ValueError("Batch response missing items list")

            by_idx: dict[int, dict] = {}
            for item in items:
                if isinstance(item, dict) and "index" in item:
                    try:
                        by_idx[int(item["index"])] = item
                    except (TypeError, ValueError):
                        continue

            for idx, fb in enumerate(chunk_fallbacks):
                if idx in by_idx:
                    results[start + idx] = _summary_from_dict(by_idx[idx], fb)
        except (requests.RequestException, KeyError, IndexError, ValueError, json.JSONDecodeError) as exc:
            logger.warning("Batch AI summarization (%s) failed, using fallback for %d items: %s", provider, len(chunk), exc)

    return results
