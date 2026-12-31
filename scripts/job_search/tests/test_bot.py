"""Unit and integration tests for the upgraded Python job search worker."""

from __future__ import annotations

import io
import json
import sys
from datetime import date
from pathlib import Path
from unittest.mock import MagicMock, patch

import requests

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from config import AppConfig
from enricher import is_listing_url, parse_jd_html
from filters import passes_keyword_filter
from models import (
    JobPost,
    JobSummary,
    canonicalize_url,
    compute_job_fingerprint,
    unwrap_google_redirect,
)
from search import main as cli_main
from search import run_scan
from sources.github_jobs import collect_github_vn_jobs
from sources.rss_alerts import parse_feed_xml
from storage import JobStorage
from summarizer import summarize_job

SAMPLE_GOOGLE_ALERT_ATOM = """<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Google Alert - intern backend</title>
  <entry>
    <id>tag:google.com,2013:googlealerts/feed:1</id>
    <title type="html">&lt;b&gt;Backend Intern&lt;/b&gt; (Python / FastAPI)</title>
    <link href="https://www.google.com/url?rct=j&amp;sa=t&amp;url=https://topdev.vn/jobs/backend-intern-123?utm_source=alert&amp;ct=ga"/>
    <published>2026-12-13T08:00:00Z</published>
    <content type="html">Tuyển &lt;b&gt;thực tập sinh Backend&lt;/b&gt; làm Python, SQL tại TP.HCM.</content>
  </entry>
</feed>
"""


def test_unwrap_and_canonicalize_url() -> None:
    wrapped = (
        "https://www.google.com/url?rct=j&sa=t"
        "&url=https://www.linkedin.com/jobs/view/12345/?trk=public_jobs"
    )
    assert unwrap_google_redirect(wrapped) == "https://www.linkedin.com/jobs/view/12345/?trk=public_jobs"
    assert canonicalize_url(wrapped) == "https://www.linkedin.com/jobs/view/12345"


def test_parse_google_alert_atom_feed() -> None:
    posts = parse_feed_xml(SAMPLE_GOOGLE_ALERT_ATOM, feed_url="https://www.google.com/alerts/feeds/1")
    assert len(posts) == 1
    assert posts[0].title == "Backend Intern (Python / FastAPI)"
    assert posts[0].canonical_url == "https://topdev.vn/jobs/backend-intern-123"


def test_keyword_filter_rules() -> None:
    cfg = AppConfig()
    good_job = JobPost(
        title="Backend Developer Intern (Java/Spring)",
        url="https://ybox.vn/jobs/1",
        snippet="Tìm sinh viên thực tập Java, SQL.",
        source="rss",
    )
    assert passes_keyword_filter(good_job, cfg) == (True, "ok")
    assert passes_keyword_filter(good_job, cfg, required_query="java") == (True, "ok")
    assert not passes_keyword_filter(good_job, cfg, required_query="golang")[0]

    cv_review_post = JobPost(
        title="Nhờ mọi người góp ý CV thực tập sinh IT Backend",
        url="https://facebook.com/groups/123/posts/456",
        snippet="Mình sinh viên năm 3 muốn chỉnh sửa CV xin intern IT.",
        source="search:serper",
    )
    assert not passes_keyword_filter(cv_review_post, cfg)[0]

    google_goto_post = JobPost(
        title="[Intern] Java Backend Developer",
        url="https://www.google.com/goto?gsessionid=abc&url=xyz",
        snippet="Tuyển dụng Java Backend Intern",
        source="search:serper",
    )
    assert passes_keyword_filter(google_goto_post, cfg) == (False, "invalid_google_goto_url")


def test_vietnam_and_hcm_tayninh_longan_location_filter() -> None:
    cfg = AppConfig()  # defaults to vietnam_only=True, allowed_locations=["hcm", "tay_ninh", "long_an"]

    # 1. Foreign jobs (India news/domains/cities) must be blocked immediately
    india_news = JobPost(
        title="India tech sector added 260,000 software intern jobs",
        url="https://www.moneycontrol.com/news/it-jobs-123.html",
        snippet="Hiring software developer interns in Bengaluru, India.",
        source="rss:google_alerts",
    )
    ok_in, reason_in = passes_keyword_filter(india_news, cfg)
    assert not ok_in and reason_in.startswith("foreign_")

    india_linkedin = JobPost(
        title="Hiring Fullstack Developer Intern (Java/React)",
        url="https://www.linkedin.com/posts/hr_hiring-internship-123",
        snippet="Location: Hyderabad / Pune, India. Apply now!",
        source="rss:google_alerts",
    )
    ok_li, reason_li = passes_keyword_filter(india_linkedin, cfg)
    assert not ok_li and reason_li == "foreign_location:india"

    # 2. Hanoi-only or Da Nang-only jobs must be blocked
    hanoi_only = JobPost(
        title="[Hà Nội] Tuyển Backend Intern (Golang)",
        url="https://topdev.vn/detail-jobs/go-hn-1",
        snippet="Làm việc tại Cầu Giấy, Hà Nội.",
        source="search:serper",
    )
    ok_hn, reason_hn = passes_keyword_filter(hanoi_only, cfg)
    assert not ok_hn and reason_hn == "outside_target_location:hn"

    # 3. Multi-branch job (Hà Nội & TP.HCM) MUST PASS
    multi_city = JobPost(
        title="Tuyển Fresher Java Developer (Hà Nội & TP.HCM)",
        url="https://topdev.vn/detail-jobs/java-multi-2",
        snippet="Văn phòng tại Cầu Giấy (HN) và Quận 7 (TP.HCM).",
        source="search:serper",
    )
    assert passes_keyword_filter(multi_city, cfg) == (True, "ok")

    # 4. Long An (Đức Hòa / Bến Lức / Tân An) & Tây Ninh (Trảng Bàng) & HCM districts MUST PASS
    long_an_job = JobPost(
        title="Thực tập sinh IT / Lập trình Phần mềm",
        url="https://jobsgo.vn/viec-lam/it-intern-999.html",
        snippet="Làm việc tại KCN Đức Hòa, Long An (Tây Ninh mới).",
        source="rss:google_alerts",
    )
    assert passes_keyword_filter(long_an_job, cfg) == (True, "ok")

    tay_ninh_job = JobPost(
        title="Fresher Software Developer (.NET / SQL)",
        url="https://careerviet.vn/vi/tim-viec-lam/net-fresher.123.html",
        snippet="Địa điểm làm việc: KCN Phước Đông, Gò Dầu / Trảng Bàng, Tây Ninh.",
        source="search:serper",
    )
    assert passes_keyword_filter(tay_ninh_job, cfg) == (True, "ok")


def test_context_aware_senior_filter() -> None:
    cfg = AppConfig()
    # Senior-only title must be rejected even if snippet mentions mentoring juniors
    senior_job = JobPost(
        title="Senior Backend Developer (Golang)",
        url="https://topdev.vn/detail-jobs/senior-go-99",
        snippet="Lead team and mentor intern/fresher developers in Go.",
        source="search:serper",
    )
    ok, reason = passes_keyword_filter(senior_job, cfg)
    assert not ok and reason.startswith("senior_only_title:")

    # Intern job mentioning Senior/Tech Lead mentor in snippet or title MUST PASS!
    mentored_intern = JobPost(
        title="Backend Intern (Golang) - Mentor bởi Senior",
        url="https://topdev.vn/detail-jobs/intern-go-100",
        snippet="Được đào tạo trực tiếp bởi Tech Lead và Senior Developer, báo cáo cho Project Manager.",
        source="search:serper",
    )
    assert passes_keyword_filter(mentored_intern, cfg) == (True, "ok")


def test_listing_url_and_expired_filter() -> None:
    cfg = AppConfig(max_job_age_days=45)
    today = date(2026, 12, 31)

    assert is_listing_url("https://itviec.com/it-jobs/python-ha-noi")
    assert not is_listing_url("https://itviec.com/it-jobs/backend-intern-acme-1234")
    assert is_listing_url("https://topdev.vn/viec-lam-it/golang")
    assert is_listing_url("https://example.com/jobs", title="Top 25 việc làm Intern IT lương cao")

    expired_deadline_job = JobPost(
        title="Fresher Python Developer",
        url="https://topdev.vn/detail-jobs/python-1",
        snippet="Tuyển Fresher Python FastAPI. Hạn nộp: 15/11/2026.",
        source="search:serper",
    )
    ok, reason = passes_keyword_filter(expired_deadline_job, cfg, today=today)
    assert not ok and reason.startswith("expired_deadline:")

    archived_year_job = JobPost(
        title="[Tuyển thực tập 2024] Backend Java Intern",
        url="https://ybox.vn/tuyen-dung/java-intern-2024",
        snippet="Thực tập Java Spring Boot.",
        source="search:serper",
    )
    ok2, reason2 = passes_keyword_filter(archived_year_job, cfg, today=today)
    assert not ok2 and reason2.startswith("expired_year_in_title:")


def test_sqlite_deduplication_and_recent(tmp_path: Path) -> None:
    storage = JobStorage(tmp_path / "test_jobs.db")
    job = JobPost(
        title="Fresher Python Backend",
        url="https://topdev.vn/jobs/999?utm_source=fb",
        snippet="Python FastAPI",
        source="search:serper",
    )
    summary = summarize_job(job, AppConfig(ai_provider="none"))
    storage.save_job(job, status="notified", summary=summary)

    same_job = JobPost(
        title="Fresher Python Backend",
        url="https://topdev.vn/jobs/999/?fbclid=xyz",
        snippet="Python FastAPI",
        source="rss:google_alerts",
    )
    assert storage.is_seen(same_job.url_hash)
    recent = storage.get_recent_jobs(limit=5)
    assert len(recent) == 1
    assert recent[0]["url"] == "https://topdev.vn/jobs/999"
    assert len(recent[0]["short_id"]) == 12


def test_cross_platform_fingerprint_dedup(tmp_path: Path) -> None:
    fp1 = compute_job_fingerprint("Công ty Cổ phần Acme Tech Việt Nam", "Backend Intern (Go)", "TP.HCM")
    fp2 = compute_job_fingerprint("Acme Tech JSC", "Thực tập sinh Back-end Golang", "Hồ Chí Minh")
    assert fp1 != "" and fp1 == fp2

    # Unknown company placeholders must never collide
    assert compute_job_fingerprint("Xem trong link", "Backend Intern", "Hà Nội") == ""

    storage = JobStorage(tmp_path / "cross.db")
    j1 = JobPost(title="Backend Intern", url="https://topdev.vn/detail-jobs/acme-1", snippet="Go", source="topdev")
    s1 = JobSummary(
        is_relevant=True,
        role="Backend Intern (Go)",
        company="Công ty TNHH Acme Tech",
        level="Intern",
        location="TP.HCM",
        tech_stack=["Go"],
        score=9,
    )
    storage.save_job(j1, status="notified", summary=s1)
    assert storage.is_duplicate_fingerprint(fp2)


def test_adhoc_query_does_not_poison_sqlite(tmp_path: Path) -> None:
    cfg = AppConfig(
        db_path=tmp_path / "adhoc.db",
        rss_feeds=["https://www.google.com/alerts/feeds/test"],
        search_provider="none",
        ai_provider="none",
    )
    rss_resp = MagicMock()
    rss_resp.raise_for_status.return_value = None
    rss_resp.text = SAMPLE_GOOGLE_ALERT_ATOM

    # 1. Ad-hoc scan for "golang" must skip the Python RSS job WITHOUT saving it as filtered_out
    with patch("sources.rss_alerts.requests.get", return_value=rss_resp):
        stats_adhoc, jobs_adhoc = run_scan(cfg, dry_run=False, adhoc_query="golang")

    assert jobs_adhoc == []
    assert stats_adhoc.filtered_out == 1

    # 2. Subsequent regular daily scan MUST still pick up and notify that Python job!
    with patch("sources.rss_alerts.requests.get", return_value=rss_resp):
        stats_daily, jobs_daily = run_scan(cfg, dry_run=False, adhoc_query="")

    assert stats_daily.notified == 1
    assert len(jobs_daily) == 1


def test_ai_transient_failure_does_not_mark_notified(tmp_path: Path) -> None:
    cfg = AppConfig(
        db_path=tmp_path / "ai_err.db",
        rss_feeds=["https://www.google.com/alerts/feeds/test"],
        search_provider="none",
        ai_provider="gemini",
        gemini_api_key="fake-key",
        enable_jd_enrich="false",
    )
    rss_resp = MagicMock()
    rss_resp.raise_for_status.return_value = None
    rss_resp.text = SAMPLE_GOOGLE_ALERT_ATOM

    with patch("sources.rss_alerts.requests.get", return_value=rss_resp):
        with patch("summarizer.requests.post", side_effect=requests.ConnectionError("network down")):
            stats, jobs = run_scan(cfg, dry_run=False)

    assert stats.ai_errors == 1
    assert stats.notified == 0
    assert jobs == []
    assert JobStorage(cfg.db_path).get_stats()["total"] == 0


def test_parse_jd_html_jsonld_and_github_collector() -> None:
    sample_html = """
    <html><head>
    <script type="application/ld+json">
    {
      "@context": "https://schema.org",
      "@type": "JobPosting",
      "title": "Golang Backend Intern",
      "datePosted": "2026-12-28",
      "validThrough": "2027-01-31",
      "jobLocationType": "TELECOMMUTE",
      "hiringOrganization": {"@type": "Organization", "name": "VNG Cloud"},
      "jobLocation": {"@type": "Place", "address": {"addressLocality": "TP.HCM"}},
      "baseSalary": {"currency": "VND", "value": {"minValue": 4000000, "maxValue": 6000000, "unitText": "MONTH"}},
      "description": "<p>Phát triển microservices bằng <b>Golang</b>, PostgreSQL, Docker.</p>"
    }
    </script>
    </head><body></body></html>
    """
    parsed = parse_jd_html(sample_html)
    assert parsed["company"] == "VNG Cloud"
    assert parsed["location"] == "TP.HCM"
    assert parsed["work_mode"] == "Remote"
    assert parsed["deadline"] == "2027-01-31"
    assert "4000000 - 6000000 VND" in parsed["salary"]
    assert "Golang" in parsed["body_text"]

    gh_resp = MagicMock(status_code=200)
    gh_resp.raise_for_status.return_value = None
    gh_resp.json.return_value = [
        {
            "title": "[HN] Tuyển Backend Intern (Go / Python)",
            "html_url": "https://github.com/awesome-jobs/vietnam/issues/9999",
            "created_at": "2026-12-30T10:00:00Z",
            "labels": [{"name": "Intern"}, {"name": "Backend"}],
            "body": "Công ty tuyển thực tập sinh Golang tại Hà Nội, trợ cấp 5M.",
        }
    ]
    with patch("sources.github_jobs.requests.get", return_value=gh_resp):
        gh_jobs = collect_github_vn_jobs(["awesome-jobs/vietnam"], max_age_days=3650)
    assert len(gh_jobs) == 1
    assert gh_jobs[0].source == "github:awesome-jobs/vietnam"


def test_summarizer_gemini_and_fallback() -> None:
    job = JobPost(
        title="Thực tập sinh Backend Node.js",
        url="https://topdev.vn/jobs/555",
        snippet="Làm việc với Node.js, PostgreSQL, Docker tại TP.HCM.",
        source="search:serper",
    )
    mock_resp = MagicMock(status_code=200)
    mock_resp.raise_for_status.return_value = None
    mock_resp.json.return_value = {
        "candidates": [
            {
                "content": {
                    "parts": [
                        {
                            "text": json.dumps(
                                {
                                    "is_relevant": True,
                                    "reason": "Phù hợp",
                                    "role": "Backend Intern (Node.js)",
                                    "company": "ABC Tech",
                                    "level": "Intern",
                                    "location": "TP.HCM",
                                    "salary": "4 triệu",
                                    "work_mode": "Hybrid",
                                    "tech_stack": ["Node.js", "PostgreSQL"],
                                    "requirements": "Biết Node.js cơ bản.",
                                    "benefits": "Hỗ trợ 4 triệu",
                                    "score": 9,
                                }
                            )
                        }
                    ]
                }
            }
        ]
    }
    ai_cfg = AppConfig(ai_provider="gemini", gemini_api_key="fake-key")
    with patch("summarizer.requests.post", return_value=mock_resp):
        summary = summarize_job(job, ai_cfg)
    assert summary.used_ai
    assert summary.score == 9
    assert summary.salary == "4 triệu"
    assert summary.work_mode == "Hybrid"


def test_summarizer_gemini_404_auto_discovers_model() -> None:
    import summarizer

    summarizer._DISCOVERED_GEMINI_MODEL = ""
    job = JobPost(
        title="Backend Intern",
        url="https://topdev.vn/jobs/777",
        snippet="Python",
        source="search:serper",
    )
    not_found_resp = MagicMock(status_code=404)
    models_resp = MagicMock(status_code=200)
    models_resp.raise_for_status.return_value = None
    models_resp.json.return_value = {
        "models": [
            {"name": "models/gemini-3.5-flash-lite", "supportedGenerationMethods": ["generateContent"]},
            {"name": "models/gemini-3.8-flash", "supportedGenerationMethods": ["generateContent"]},
        ]
    }
    ok_resp = MagicMock(status_code=200)
    ok_resp.raise_for_status.return_value = None
    ok_resp.json.return_value = {
        "candidates": [{"content": {"parts": [{"text": json.dumps({"is_relevant": True, "score": 8})}]}}]
    }

    ai_cfg = AppConfig(ai_provider="gemini", gemini_api_key="fake-key", gemini_model="gemini-2.5-flash")
    with patch("summarizer.requests.post", side_effect=[not_found_resp, ok_resp]) as mock_post:
        with patch("summarizer.requests.get", return_value=models_resp):
            summary = summarize_job(job, ai_cfg)

    assert summary.used_ai
    assert summary.score == 8
    assert "gemini-3.8-flash" in mock_post.call_args_list[-1].args[0]


def test_summarizer_batch_filters_irrelevant() -> None:
    from summarizer import summarize_jobs_batch

    jobs = [
        JobPost(title="Backend Intern", url="https://topdev.vn/jobs/1", snippet="Python", source="serper"),
        JobPost(title="Chia sẻ lộ trình IT", url="https://blog.vn/1", snippet="Kinh nghiệm", source="serper"),
    ]
    batch_resp = MagicMock(status_code=200)
    batch_resp.raise_for_status.return_value = None
    batch_resp.json.return_value = {
        "candidates": [
            {
                "content": {
                    "parts": [
                        {
                            "text": json.dumps(
                                {
                                    "items": [
                                        {"index": 0, "is_relevant": True, "role": "Backend Intern", "score": 9},
                                        {"index": 1, "is_relevant": False, "reason": "Blog chia sẻ", "score": 2},
                                    ]
                                }
                            )
                        }
                    ]
                }
            }
        ]
    }
    cfg = AppConfig(ai_provider="gemini", gemini_api_key="fake-key", gemini_model="gemini-flash-latest")
    with patch("summarizer.requests.post", return_value=batch_resp) as mock_post:
        results = summarize_jobs_batch(jobs, cfg, batch_size=10)

    assert mock_post.call_count == 1
    assert results[0].is_relevant and results[0].score == 9
    assert not results[1].is_relevant


def test_run_scan_and_cli_emit_json_and_advise(tmp_path: Path, capsys, monkeypatch) -> None:
    db_path = tmp_path / "cli.db"
    monkeypatch.setenv("BOT_DB_PATH", str(db_path))
    monkeypatch.setenv("GOOGLE_ALERTS_RSS_URLS", "https://www.google.com/alerts/feeds/test")
    monkeypatch.setenv("SEARCH_PROVIDER", "none")
    monkeypatch.setenv("AI_PROVIDER", "none")

    rss_resp = MagicMock()
    rss_resp.raise_for_status.return_value = None
    rss_resp.text = SAMPLE_GOOGLE_ALERT_ATOM

    with patch("sources.rss_alerts.requests.get", return_value=rss_resp):
        rc = cli_main(["--emit-json"])

    assert rc == 0
    payload = json.loads(capsys.readouterr().out)
    assert payload["stats"]["collected"] == 1
    assert payload["stats"]["notified"] == 1
    assert len(payload["jobs"]) == 1
    assert payload["jobs"][0]["url"] == "https://topdev.vn/jobs/backend-intern-123"

    # Second run skips already seen job
    cfg = AppConfig.from_env()
    with patch("sources.rss_alerts.requests.get", return_value=rss_resp):
        stats2, jobs2 = run_scan(cfg)
    assert stats2.already_seen == 1
    assert jobs2 == []

    # Test --advise-json CLI mode
    stdin_payload = json.dumps({
        "job": payload["jobs"][0],
        "cv_profile": "Sinh viên CNTT biết Python, FastAPI, PostgreSQL, Docker",
    })
    monkeypatch.setattr("sys.stdin", io.StringIO(stdin_payload))
    rc_adv = cli_main(["--advise-json"])
    assert rc_adv == 0
    adv_out = json.loads(capsys.readouterr().out)
    assert "Python" in adv_out["advice"]
    assert adv_out["used_ai"] is False
