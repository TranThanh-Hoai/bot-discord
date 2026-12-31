"""AI job summarization & CV/Interview coaching using Gemini or OpenAI REST APIs."""

from __future__ import annotations

import json
import logging
import re
import time
from datetime import date

import requests

from config import AppConfig
from models import JobPost, JobSummary

logger = logging.getLogger(__name__)

PROMPT_TEMPLATE = """Bạn là trợ lý tuyển dụng IT tại Việt Nam. Hôm nay là ngày {today}.
Hãy phân tích tin tuyển dụng dưới đây cho ứng viên có hồ sơ:
"{profile}"
Khu vực làm việc bắt buộc: "{target_locations}"

Trả về DUY NHẤT một JSON object hợp lệ với các trường:
{{
  "is_relevant": true/false (CHỈ true khi: [1] đây là tin DOANH NGHIỆP/HR tuyển vị trí Intern/Fresher/Entry IT thật, [2] CÒN HẠN ứng tuyển so với {today}, và [3] địa điểm làm việc nằm tại {target_locations}; BẮT BUỘC false nếu là tin nước ngoài như Ấn Độ/Mỹ/Âu, tin chỉ tuyển Onsite tại tỉnh/thành khác ngoài khu vực trên như Hà Nội/Đà Nẵng, bài xin việc/hỏi đáp/sửa CV, trang danh mục tổng hợp, khóa học, hoặc Senior/Middle đòi >= 2 năm kinh nghiệm),
  "reason": "Lý do ngắn gọn (bằng tiếng Việt)",
  "role": "Tên vị trí ngắn gọn (vd: Backend Intern (Go))",
  "company": "Tên công ty (hoặc 'Chưa rõ')",
  "level": "Intern | Fresher | Junior | Khác",
  "location": "Thành phố/Địa điểm ngắn gọn (vd: Hà Nội, TP.HCM, Đà Nẵng, Remote, hoặc 'Chưa rõ')",
  "work_mode": "Onsite | Hybrid | Remote | ''",
  "salary": "Mức lương / trợ cấp nếu có (vd: '3 - 5 triệu', 'Thỏa thuận', hoặc '')",
  "deadline": "Hạn nộp dạng YYYY-MM-DD hoặc DD/MM/YYYY nếu có, không rõ để ''",
  "tech_stack": ["Python", "SQL", "..."],
  "requirements": "Tóm tắt yêu cầu chính trong 1-2 câu tiếng Việt",
  "benefits": "Quyền lợi/hỗ trợ nổi bật nếu có (hoặc 'Chưa đề cập')",
  "score": 1-10 (độ phù hợp với hồ sơ ứng viên)
}}

--- TIN TUYỂN DỤNG ---
Tiêu đề: {title}
Nguồn: {source}
URL: {url}
Ngày đăng / Gợi ý: {hints}
Nội dung:
{snippet}
"""

BATCH_PROMPT_TEMPLATE = """Bạn là trợ lý tuyển dụng IT tại Việt Nam. Hôm nay là ngày {today}.
Hãy phân tích danh sách {count} tin tuyển dụng dưới đây cho ứng viên có hồ sơ:
"{profile}"
Khu vực làm việc bắt buộc: "{target_locations}"

Trả về DUY NHẤT một JSON object hợp lệ có dạng:
{{
  "items": [
    {{
      "index": 0,
      "is_relevant": true/false (CHỈ true khi là tin DOANH NGHIỆP/HR tuyển Intern/Fresher/Entry IT thật, còn hạn so với {today}, VÀ làm việc tại {target_locations}; BẮT BUỘC false nếu ở nước ngoài, chỉ tuyển tại tỉnh/thành khác như Hà Nội/Đà Nẵng, bài xin việc/hỏi đáp/sửa CV, trang danh mục tổng hợp, khóa học, tin quá hạn, hoặc Senior/Middle đòi >= 2 năm kinh nghiệm),
      "reason": "Lý do ngắn gọn (tiếng Việt)",
      "role": "Tên vị trí ngắn gọn",
      "company": "Tên công ty (hoặc 'Chưa rõ')",
      "level": "Intern | Fresher | Junior | Khác",
      "location": "Địa điểm (hoặc 'Chưa rõ')",
      "work_mode": "Onsite | Hybrid | Remote | ''",
      "salary": "Mức lương/trợ cấp nếu có hoặc ''",
      "deadline": "Hạn nộp nếu có hoặc ''",
      "tech_stack": ["Python", "SQL"],
      "requirements": "Tóm tắt yêu cầu chính trong 1-2 câu tiếng Việt",
      "benefits": "Quyền lợi nổi bật nếu có (hoặc 'Chưa đề cập')",
      "score": 1-10
    }}
  ]
}}

--- DANH SÁCH TIN ---
{jobs_block}
"""

CV_ADVICE_PROMPT_TEMPLATE = """Bạn là Mentor tuyển dụng IT thực chiến tại Việt Nam.
Hãy tư vấn ngắn gọn, súc tích bằng tiếng Việt (định dạng Markdown đẹp cho Discord, tổng độ dài dưới 1500 ký tự) giúp ứng viên chuẩn bị ứng tuyển vào JD dưới đây.

--- HỒ SƠ / KỸ NĂNG ỨNG VIÊN ---
{cv_profile}

--- THÔNG TIN VỊ TRÍ TUYỂN DỤNG (JD) ---
- Vị trí: [{level}] {role} tại {company}
- Địa điểm: {location} {work_mode}
- Tech Stack yêu cầu: {tech_stack}
- Yêu cầu chính: {requirements}
- Quyền lợi / Lương: {benefits} {salary}
- URL: {url}

Hãy trả về văn bản Markdown gồm đúng 4 mục ngắn gọn:
1. 🎯 **Đánh giá độ khớp (X/10):** 1-2 câu nhận xét thẳng thắn điểm mạnh & khoảng trống giữa hồ sơ ứng viên và JD.
2. 📝 **3 Điểm cần nhấn mạnh / chỉnh sửa trong CV:** Gợi ý cụ thể từ khóa, project hoặc kỹ năng cần đẩy lên đầu CV cho đúng JD này.
3. 🎤 **3 Câu hỏi phỏng vấn kỹ thuật dễ gặp nhất:** Sát với Tech Stack của JD kèm gợi ý hướng trả lời 1 dòng.
4. ✉️ **Câu mở đầu gửi HR / Cover note mẫu (2 câu):** Lịch sự, tự tin, đi thẳng vào giá trị.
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

    company = str(data.get("company") or "").strip()
    if not company or company in {"Chưa rõ", "Xem trong link"}:
        company = fallback.company if fallback.company not in {"Xem trong link", ""} else (company or "Xem trong link")

    location = str(data.get("location") or "").strip()
    if not location or location in {"Chưa rõ", "Xem trong link"}:
        location = fallback.location if fallback.location not in {"Xem trong link", ""} else (location or "Chưa rõ")

    return JobSummary(
        is_relevant=bool(data.get("is_relevant", True)),
        role=str(data.get("role") or fallback.role).strip(),
        company=company,
        level=str(data.get("level") or fallback.level).strip(),
        location=location,
        tech_stack=tech_stack or fallback.tech_stack,
        requirements=str(data.get("requirements") or fallback.requirements).strip(),
        benefits=str(data.get("benefits") or fallback.benefits).strip(),
        salary=str(data.get("salary") or fallback.salary or "").strip(),
        work_mode=str(data.get("work_mode") or fallback.work_mode or "").strip(),
        deadline=str(data.get("deadline") or fallback.deadline or "").strip(),
        reason=str(data.get("reason") or "").strip(),
        score=score,
        used_ai=True,
        ai_failed=False,
    )


def _parse_ai_json(raw_text: str, fallback: JobSummary) -> JobSummary:
    data = json.loads(_strip_json_fences(raw_text))
    return _summary_from_dict(data, fallback)


def build_fallback_summary(
    job: JobPost,
    config: AppConfig,
    ai_failed: bool = False,
) -> JobSummary:
    """Generate a deterministic summary when no AI key is configured or API fails."""
    text_lower = job.searchable_text.lower()
    if "intern" in text_lower or "thực tập" in text_lower or "thuc tap" in text_lower or "tts" in text_lower:
        level = "Intern"
    elif "fresher" in text_lower:
        level = "Fresher"
    elif "junior" in text_lower:
        level = "Junior"
    else:
        level = "Entry / IT"

    skip_tokens = {
        "it",
        "software",
        "developer",
        "dev",
        "backend",
        "back-end",
        "frontend",
        "front-end",
        "fullstack",
        "full-stack",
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

    location = job.location_hint or "Xem trong link"
    if location == "Xem trong link":
        if any(k in text_lower for k in ("tp.hcm", "hồ chí minh", "ho chi minh", "tphcm", "thủ đức", "sài gòn")):
            location = "TP.HCM"
        elif any(k in text_lower for k in ("tây ninh", "tay ninh", "trảng bàng", "gò dầu")):
            location = "Tây Ninh"
        elif any(k in text_lower for k in ("long an", "đức hòa", "bến lức", "tân an", "cần giuộc")):
            location = "Long An"
        elif "hà nội" in text_lower or "ha noi" in text_lower:
            location = "Hà Nội"
        elif "đà nẵng" in text_lower or "da nang" in text_lower:
            location = "Đà Nẵng"
        elif "remote" in text_lower:
            location = "Remote"

    work_mode = job.work_mode_hint
    if not work_mode:
        if "remote" in text_lower:
            work_mode = "Remote"
        elif "hybrid" in text_lower:
            work_mode = "Hybrid"

    desc_source = job.best_description
    snippet = desc_source[:280].strip()
    if len(desc_source) > 280:
        snippet += "..."

    return JobSummary(
        is_relevant=not ai_failed,
        role=job.title[:120],
        company=job.company_hint or "Xem trong link",
        level=level,
        location=location,
        tech_stack=detected_stack,
        requirements=snippet or "Không có đoạn trích mô tả.",
        benefits="Xem chi tiết tại link ứng tuyển",
        salary=job.salary_hint,
        work_mode=work_mode,
        deadline=job.deadline,
        reason="Lỗi kết nối AI (chờ thử lại)" if ai_failed else "Tóm tắt tự động (không dùng AI)",
        score=0 if ai_failed else 6,
        used_ai=False,
        ai_failed=ai_failed,
    )


def _format_job_hints(job: JobPost) -> str:
    parts = []
    if job.published_at:
        parts.append(f"Đăng={job.published_at}")
    if job.deadline:
        parts.append(f"Hạn={job.deadline}")
    if job.company_hint:
        parts.append(f"Công ty={job.company_hint}")
    if job.location_hint:
        parts.append(f"Địa điểm={job.location_hint}")
    if job.salary_hint:
        parts.append(f"Lương={job.salary_hint}")
    if job.work_mode_hint:
        parts.append(f"Hình thức={job.work_mode_hint}")
    return " | ".join(parts) or "Không có"


_DISCOVERED_GEMINI_MODEL: str = ""


def _post_gemini_generate(
    model: str,
    prompt: str,
    config: AppConfig,
    json_mode: bool = True,
) -> requests.Response:
    url = (
        f"https://generativelanguage.googleapis.com/v1beta/models/"
        f"{model}:generateContent"
    )
    gen_cfg: dict[str, object] = {"temperature": 0.25}
    if json_mode:
        gen_cfg["responseMimeType"] = "application/json"

    payload = {
        "contents": [{"parts": [{"text": prompt}]}],
        "generationConfig": gen_cfg,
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


def _call_gemini(prompt: str, config: AppConfig, json_mode: bool = True) -> str:
    global _DISCOVERED_GEMINI_MODEL
    primary = _DISCOVERED_GEMINI_MODEL or config.gemini_model
    resp: requests.Response | None = None
    first_err = ""
    try:
        resp = _post_gemini_generate(primary, prompt, config, json_mode=json_mode)
    except requests.Timeout as exc:
        first_err = f"Timeout ({exc})"

    if resp is None or resp.status_code in (404, 429, 503):
        if resp is not None:
            first_err = _extract_gemini_error(resp)
        try:
            candidates = _list_gemini_flash_models(config)
        except requests.RequestException:
            candidates = ["gemini-flash-lite-latest", "gemini-3.5-flash-lite"]

        for candidate in candidates:
            if candidate == primary:
                continue
            try:
                alt_resp = _post_gemini_generate(candidate, prompt, config, json_mode=json_mode)
            except requests.Timeout:
                continue
            if alt_resp.status_code < 400:
                logger.info("Gemini switched from %s (%s) to %s", primary, first_err, candidate)
                _DISCOVERED_GEMINI_MODEL = candidate
                resp = alt_resp
                break
        else:
            if resp is not None and resp.status_code in (429, 503):
                logger.warning("Gemini %d on %s: %s", resp.status_code, primary, first_err)
                time.sleep(3.0)
                resp = _post_gemini_generate(primary, prompt, config, json_mode=json_mode)

    if resp is None:
        raise requests.ReadTimeout(f"Gemini timed out on {primary} and fallback models")

    if isinstance(resp.status_code, int) and resp.status_code >= 400:
        detail = _extract_gemini_error(resp)
        raise requests.HTTPError(f"{resp.status_code} ({detail})", response=resp)
    resp.raise_for_status()

    data = resp.json()
    candidates = data.get("candidates") or []
    parts = candidates[0]["content"]["parts"]
    return "".join(part.get("text", "") for part in parts)


def _call_openai(prompt: str, config: AppConfig, json_mode: bool = True) -> str:
    url = "https://api.openai.com/v1/chat/completions"
    sys_msg = (
        "Bạn trả về JSON chuẩn theo đúng schema được yêu cầu."
        if json_mode
        else "Bạn là Mentor tuyển dụng IT thực chiến, trả lời ngắn gọn bằng Markdown tiếng Việt."
    )
    payload: dict[str, object] = {
        "model": config.openai_model,
        "temperature": 0.25,
        "messages": [
            {"role": "system", "content": sys_msg},
            {"role": "user", "content": prompt},
        ],
    }
    if json_mode:
        payload["response_format"] = {"type": "json_object"}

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
    """Summarize and evaluate a job post using AI, marking ai_failed cleanly on outage."""
    provider = resolve_ai_provider(config)
    fallback = build_fallback_summary(job, config, ai_failed=False)
    if provider == "none":
        return fallback

    prompt = PROMPT_TEMPLATE.format(
        today=date.today().isoformat(),
        profile=config.candidate_profile,
        target_locations=config.target_locations_label(),
        title=job.title,
        source=job.source,
        url=job.canonical_url,
        hints=_format_job_hints(job),
        snippet=(job.best_description[:2200] or "(Không có mô tả chi tiết)"),
    )

    try:
        if provider == "gemini":
            raw_text = _call_gemini(prompt, config, json_mode=True)
        elif provider == "openai":
            raw_text = _call_openai(prompt, config, json_mode=True)
        else:
            return fallback
        return _parse_ai_json(raw_text, fallback)
    except (requests.RequestException, KeyError, IndexError, ValueError, json.JSONDecodeError) as exc:
        logger.warning("AI summarization (%s) failed, marking ai_failed: %s", provider, exc)
        return build_fallback_summary(job, config, ai_failed=True)


def summarize_jobs_batch(
    jobs: list[JobPost],
    config: AppConfig,
    batch_size: int = 10,
) -> list[JobSummary]:
    """Summarize multiple jobs in batches to cut latency and avoid AI rate limits."""
    if not jobs:
        return []

    provider = resolve_ai_provider(config)
    if provider == "none":
        return [build_fallback_summary(job, config, ai_failed=False) for job in jobs]

    results = [build_fallback_summary(job, config, ai_failed=True) for job in jobs]
    safe_batch = max(1, min(batch_size, 12))
    today_iso = date.today().isoformat()

    for start in range(0, len(jobs), safe_batch):
        chunk = jobs[start : start + safe_batch]

        if len(chunk) == 1:
            results[start] = summarize_job(chunk[0], config)
            continue

        blocks = []
        for idx, job in enumerate(chunk):
            desc = (job.best_description[:900] or "(Không có mô tả)").replace("\n", " ")
            hints = _format_job_hints(job)
            blocks.append(
                f"[{idx}] Tiêu đề: {job.title}\nNguồn: {job.source} | {hints}\n"
                f"URL: {job.canonical_url}\nNội dung: {desc}"
            )

        prompt = BATCH_PROMPT_TEMPLATE.format(
            today=today_iso,
            count=len(chunk),
            profile=config.candidate_profile,
            target_locations=config.target_locations_label(),
            jobs_block="\n\n".join(blocks),
        )

        try:
            if provider == "gemini":
                raw_text = _call_gemini(prompt, config, json_mode=True)
            elif provider == "openai":
                raw_text = _call_openai(prompt, config, json_mode=True)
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

            for idx, job in enumerate(chunk):
                base_fb = build_fallback_summary(job, config, ai_failed=False)
                if idx in by_idx:
                    results[start + idx] = _summary_from_dict(by_idx[idx], base_fb)
                else:
                    # Retry missing item individually
                    results[start + idx] = summarize_job(job, config)
        except (requests.RequestException, KeyError, IndexError, ValueError, json.JSONDecodeError) as exc:
            logger.warning(
                "Batch AI summarization (%s) failed for %d items (%s); marking ai_failed for retry",
                provider,
                len(chunk),
                exc,
            )

    return results


def _build_fallback_cv_advice(job_data: dict, cv_profile: str) -> str:
    role = job_data.get("role") or job_data.get("title") or "IT Intern/Fresher"
    company = job_data.get("company") or "Doanh nghiệp"
    stack = job_data.get("tech_stack") or []
    if isinstance(stack, str):
        stack = [s.strip() for s in stack.split(",") if s.strip()]
    stack_str = ", ".join(stack) if stack else "Kỹ năng nền tảng CNTT"
    profile_lower = cv_profile.lower()
    matched = [s for s in stack if s.lower() in profile_lower]
    missing = [s for s in stack if s.lower() not in profile_lower]

    match_line = (
        f"Trùng khớp: **{', '.join(matched)}**."
        if matched
        else "Hãy đối chiếu trực tiếp các project cá nhân với Tech Stack của JD."
    )
    gap_line = (
        f"Nên bổ sung/ôn nhanh: **{', '.join(missing)}**."
        if missing
        else "Hồ sơ của bạn đã bao phủ các từ khóa kỹ thuật chính."
    )
    return (
        f"🎯 **Đánh giá nhanh cho [{role}] — {company}** *(Chế độ gợi ý tự động)*\n"
        f"• {match_line} {gap_line}\n\n"
        f"📝 **3 Điểm nên làm nổi bật trong CV:**\n"
        f"1. Đưa các từ khóa **{stack_str}** lên phần *Skills* và *Projects* đầu trang CV.\n"
        f"2. Mô tả rõ 1–2 dự án thực tế (link GitHub, kiến trúc API/DB, số liệu hoặc tính năng cốt lõi).\n"
        f"3. Ghi rõ thời gian có thể đi làm/thực tập (full-time/part-time) phù hợp địa điểm **{job_data.get('location') or 'công ty'}**.\n\n"
        f"🎤 **3 Chủ đề phỏng vấn nên ôn kỹ:**\n"
        f"1. Kiến thức nền tảng về **{stack[0] if stack else 'ngôn ngữ lập trình chính'}** (cơ chế hoạt động, xử lý lỗi, cấu trúc dữ liệu).\n"
        f"2. Thiết kế RESTful API, truy vấn SQL (Index, Transaction, JOIN) & Git workflow.\n"
        f"3. Cách bạn tự debug, đọc tài liệu và giải quyết vấn đề trong đồ án/project gần nhất."
    )


def generate_cv_advice(
    job_data: dict,
    cv_profile: str,
    config: AppConfig,
) -> tuple[str, bool]:
    """Generate personalized CV & interview coaching for a job posting and candidate profile."""
    effective_profile = (cv_profile or "").strip() or config.candidate_profile
    provider = resolve_ai_provider(config)
    if provider == "none":
        return _build_fallback_cv_advice(job_data, effective_profile), False

    stack = job_data.get("tech_stack") or []
    if isinstance(stack, list):
        stack_str = ", ".join(str(x) for x in stack if x) or "Chưa nêu rõ"
    else:
        stack_str = str(stack) or "Chưa nêu rõ"

    prompt = CV_ADVICE_PROMPT_TEMPLATE.format(
        cv_profile=effective_profile[:1800],
        level=job_data.get("level") or "Intern/Fresher",
        role=job_data.get("role") or job_data.get("title") or "IT",
        company=job_data.get("company") or "Chưa rõ",
        location=job_data.get("location") or "Chưa rõ",
        work_mode=f"({job_data['work_mode']})" if job_data.get("work_mode") else "",
        tech_stack=stack_str,
        requirements=job_data.get("requirements") or job_data.get("title") or "",
        benefits=job_data.get("benefits") or "",
        salary=f"| Lương: {job_data['salary']}" if job_data.get("salary") else "",
        url=job_data.get("url") or "",
    )

    try:
        if provider == "gemini":
            advice = _call_gemini(prompt, config, json_mode=False).strip()
        elif provider == "openai":
            advice = _call_openai(prompt, config, json_mode=False).strip()
        else:
            return _build_fallback_cv_advice(job_data, effective_profile), False
        if advice:
            return advice[:1900], True
    except (requests.RequestException, KeyError, IndexError, ValueError) as exc:
        logger.warning("CV advice AI (%s) failed, using fallback: %s", provider, exc)

    return _build_fallback_cv_advice(job_data, effective_profile), False
