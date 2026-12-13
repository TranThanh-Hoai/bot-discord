"""Unit and integration tests for the Python job search worker."""

from __future__ import annotations

import json
import sys
from pathlib import Path
from unittest.mock import MagicMock, patch

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from config import AppConfig
from filters import passes_keyword_filter
from models import JobPost, canonicalize_url, unwrap_google_redirect
from search import main as cli_main
from search import run_scan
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
    <content type="html">Tuyển &lt;b&gt;thực tập sinh Backend&lt;/b&gt; làm Python, SQL tại Hà Nội.</content>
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


def test_run_scan_and_cli_emit_json(tmp_path: Path, capsys, monkeypatch) -> None:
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
