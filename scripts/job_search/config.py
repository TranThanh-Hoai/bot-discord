"""Configuration loader for the Intern/Fresher IT job search worker."""

from __future__ import annotations

import os
from dataclasses import dataclass, field
from pathlib import Path

BASE_DIR = Path(__file__).resolve().parent
BOT_ROOT_DIR = BASE_DIR.parent.parent


def load_dotenv(env_path: Path | None = None) -> None:
    """Load key=value pairs from .env without overriding existing environment variables."""
    candidates = [env_path] if env_path else [BOT_ROOT_DIR / ".env", BASE_DIR / ".env"]
    for path in candidates:
        if not path or not path.is_file():
            continue
        for raw_line in path.read_text(encoding="utf-8").splitlines():
            line = raw_line.strip()
            if not line or line.startswith("#") or "=" not in line:
                continue
            key, value = line.split("=", 1)
            key = key.strip()
            value = value.strip()
            if len(value) >= 2 and value[0] == value[-1] and value[0] in ('"', "'"):
                value = value[1:-1]
            if key and key not in os.environ:
                os.environ[key] = value


def _split_csv(value: str | None) -> list[str]:
    if not value:
        return []
    return [item.strip() for item in value.split(",") if item.strip()]


DEFAULT_SEARCH_QUERIES = [
    '("tuyển dụng" OR "tuyển" OR "hiring") ("intern" OR "thực tập" OR "fresher") ("backend" OR "software" OR "lập trình" OR "IT")',
    'site:linkedin.com/jobs ("intern" OR "fresher") ("backend" OR "software" OR "developer")',
    'site:topdev.vn OR site:itviec.com OR site:ybox.vn ("intern" OR "thực tập" OR "fresher") ("backend" OR "software" OR "IT")',
    'site:facebook.com ("tuyển dụng" OR "thực tập" OR "intern" OR "fresher") ("backend" OR "công nghệ phần mềm" OR "lập trình")',
]

DEFAULT_LEVEL_KEYWORDS = [
    "intern",
    "internship",
    "thực tập",
    "thuc tap",
    "tts",
    "fresher",
    "junior",
    "entry level",
    "trainee",
]

DEFAULT_DOMAIN_KEYWORDS = [
    "backend",
    "back-end",
    "software",
    "công nghệ phần mềm",
    "cong nghe phan mem",
    "lập trình",
    "lap trinh",
    "developer",
    "dev",
    "it",
    "java",
    "python",
    "node",
    "nodejs",
    "golang",
    "go",
    ".net",
    "c#",
    "php",
    "spring",
    "fastapi",
    "django",
    "sql",
    "api",
]

DEFAULT_EXCLUDE_KEYWORDS = [
    "senior",
    "middle",
    "mid-level",
    "lead",
    "tech lead",
    "team lead",
    "manager",
    "principal",
    "architect",
    "3+ years",
    "3 năm kinh nghiệm",
    "4 năm kinh nghiệm",
    "5 năm kinh nghiệm",
    "2-3 năm",
    "tối thiểu 2 năm",
    "ít nhất 2 năm",
    "minimum 2 years",
    "at least 2 years",
    "sửa cv",
    "chỉnh sửa cv",
    "review cv",
    "góp ý cv",
    "cần sửa gì",
    "tại sao khó",
    "khóa học",
    "lộ trình học",
    "em đang tìm",
    "mình đang tìm",
    "em muốn tìm",
    "mình muốn tìm",
    "em chào anh",
]


def build_adhoc_queries(keyword: str) -> list[str]:
    """Generate open-web and targeted site queries for an ad-hoc /scan keyword."""
    kw = keyword.strip()
    return [
        f'("tuyển dụng" OR "tuyển" OR "hiring") ("intern" OR "thực tập" OR "fresher") {kw}',
        f'site:linkedin.com/jobs ("intern" OR "fresher") {kw}',
        f'site:topdev.vn OR site:itviec.com OR site:ybox.vn ("intern" OR "thực tập" OR "fresher") {kw}',
        f'site:facebook.com ("tuyển dụng" OR "thực tập" OR "intern" OR "fresher") {kw}',
    ]


@dataclass
class AppConfig:
    """Application settings loaded from environment variables."""

    db_path: Path = field(default_factory=lambda: BASE_DIR / "jobs.db")
    rss_feeds: list[str] = field(default_factory=list)
    search_provider: str = "auto"  # auto | serper | tavily | google_cse | none
    search_queries: list[str] = field(default_factory=lambda: list(DEFAULT_SEARCH_QUERIES))
    search_max_results: int = 10
    search_date_restrict: str = "w1"  # d1 | w1 | m1

    serper_api_key: str = ""
    tavily_api_key: str = ""
    google_cse_api_key: str = ""
    google_cse_cx: str = ""

    ai_provider: str = "auto"  # auto | gemini | openai | none
    gemini_api_key: str = ""
    gemini_model: str = "gemini-flash-latest"
    openai_api_key: str = ""
    openai_model: str = "gpt-4o-mini"

    candidate_profile: str = "Sinh viên/Fresher IT định hướng Công nghệ phần mềm & Backend"
    min_ai_score: int = 5
    request_timeout_seconds: int = 20

    level_keywords: list[str] = field(default_factory=lambda: list(DEFAULT_LEVEL_KEYWORDS))
    domain_keywords: list[str] = field(default_factory=lambda: list(DEFAULT_DOMAIN_KEYWORDS))
    exclude_keywords: list[str] = field(default_factory=lambda: list(DEFAULT_EXCLUDE_KEYWORDS))

    @classmethod
    def from_env(cls, env_path: Path | None = None) -> "AppConfig":
        """Build AppConfig from .env and process environment variables."""
        load_dotenv(env_path)

        db_raw = os.getenv("BOT_DB_PATH", "").strip()
        db_path = Path(db_raw) if db_raw else (BASE_DIR / "jobs.db")

        queries_env = os.getenv("SEARCH_QUERIES", "").strip()
        search_queries = (
            [q.strip() for q in queries_env.split("||") if q.strip()]
            if queries_env
            else list(DEFAULT_SEARCH_QUERIES)
        )

        extra_excludes = _split_csv(os.getenv("EXTRA_EXCLUDE_KEYWORDS"))
        extra_domains = _split_csv(os.getenv("EXTRA_DOMAIN_KEYWORDS"))

        return cls(
            db_path=db_path,
            rss_feeds=_split_csv(os.getenv("GOOGLE_ALERTS_RSS_URLS")),
            search_provider=os.getenv("SEARCH_PROVIDER", "auto").strip().lower(),
            search_queries=search_queries,
            search_max_results=int(os.getenv("SEARCH_MAX_RESULTS", "10")),
            search_date_restrict=os.getenv("SEARCH_DATE_RESTRICT", "w1").strip(),
            serper_api_key=os.getenv("SERPER_API_KEY", "").strip(),
            tavily_api_key=os.getenv("TAVILY_API_KEY", "").strip(),
            google_cse_api_key=os.getenv("GOOGLE_CSE_API_KEY", "").strip(),
            google_cse_cx=os.getenv("GOOGLE_CSE_CX", "").strip(),
            ai_provider=os.getenv("AI_PROVIDER", "auto").strip().lower(),
            gemini_api_key=os.getenv("GEMINI_API_KEY", "").strip(),
            gemini_model=os.getenv("GEMINI_MODEL", "gemini-flash-latest").strip(),
            openai_api_key=os.getenv("OPENAI_API_KEY", "").strip(),
            openai_model=os.getenv("OPENAI_MODEL", "gpt-4o-mini").strip(),
            candidate_profile=os.getenv(
                "CANDIDATE_PROFILE",
                "Sinh viên/Fresher IT định hướng Công nghệ phần mềm & Backend",
            ).strip(),
            min_ai_score=int(os.getenv("MIN_AI_SCORE", "5")),
            request_timeout_seconds=int(os.getenv("REQUEST_TIMEOUT_SECONDS", "20")),
            domain_keywords=list(DEFAULT_DOMAIN_KEYWORDS) + extra_domains,
            exclude_keywords=list(DEFAULT_EXCLUDE_KEYWORDS) + extra_excludes,
        )
