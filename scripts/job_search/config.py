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


def _parse_bool(value: str | None, default: bool = True) -> bool:
    if value is None or not value.strip():
        return default
    return value.strip().lower() not in {"false", "0", "no", "off", "none"}


LOCATION_QUERY_CLAUSE = '("Hồ Chí Minh" OR "Ho Chi Minh" OR "TP.HCM" OR "TPHCM" OR "Tây Ninh" OR "Long An")'

DEFAULT_SEARCH_QUERIES = [
    f'("tuyển dụng" OR "tuyển" OR "hiring") ("intern" OR "thực tập" OR "fresher") ("backend" OR "software" OR "lập trình" OR "developer") {LOCATION_QUERY_CLAUSE}',
    'site:linkedin.com/jobs/view ("intern" OR "internship" OR "fresher") ("backend" OR "fullstack" OR "software" OR "developer") ("Ho Chi Minh" OR "Tây Ninh" OR "Long An" OR "Vietnam")',
    f'(site:topdev.vn OR site:itviec.com OR site:ybox.vn OR site:viblo.asia) ("intern" OR "thực tập" OR "fresher") ("backend" OR "software" OR "developer") {LOCATION_QUERY_CLAUSE}',
    f'(site:glints.com/vn OR site:careerviet.vn OR site:topcv.vn OR site:jobsgo.vn) ("intern" OR "thực tập sinh" OR "fresher") ("backend" OR "phần mềm" OR "developer") {LOCATION_QUERY_CLAUSE}',
    'site:facebook.com ("tuyển dụng" OR "tuyển") ("intern" OR "thực tập" OR "fresher") ("backend" OR "fullstack" OR "lập trình" OR "developer") ("HCM" OR "Hồ Chí Minh" OR "Thủ Đức" OR "Tây Ninh" OR "Long An")',
]

DEFAULT_ALLOWED_LOCATIONS = ["hcm", "tay_ninh", "long_an"]

DEFAULT_LEVEL_KEYWORDS = [
    "intern",
    "internship",
    "thực tập",
    "thuc tap",
    "tts",
    "fresher",
    "junior",
    "entry level",
    "entry-level",
    "trainee",
    "mới ra trường",
    "sinh viên năm",
]

DEFAULT_DOMAIN_KEYWORDS = [
    "backend",
    "back-end",
    "frontend",
    "front-end",
    "fullstack",
    "full-stack",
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
    "typescript",
    "javascript",
    "react",
    "nextjs",
    "vue",
    "angular",
    "flutter",
    "android",
    "ios",
    "spring",
    "fastapi",
    "django",
    "nestjs",
    "sql",
    "postgresql",
    "api",
    "devops",
    "cloud",
    "data engineer",
    "ai engineer",
    "qa",
    "tester",
    "qc",
]

DEFAULT_SENIOR_TITLE_KEYWORDS = [
    "senior",
    "sr.",
    "middle",
    "mid-level",
    "tech lead",
    "team lead",
    "leader",
    "engineering manager",
    "project manager",
    "product manager",
    "principal",
    "architect",
    "head of",
    "director",
    "cto",
]

DEFAULT_EXCLUDE_KEYWORDS = [
    "3+ years",
    "4+ years",
    "5+ years",
    "3 năm kinh nghiệm",
    "4 năm kinh nghiệm",
    "5 năm kinh nghiệm",
    "trên 2 năm kinh nghiệm",
    "trên 3 năm kinh nghiệm",
    "2-3 năm kinh nghiệm",
    "tối thiểu 2 năm",
    "ít nhất 2 năm",
    "tối thiểu 3 năm",
    "ít nhất 3 năm",
    "minimum 2 years",
    "at least 2 years",
    "minimum 3 years",
    "at least 3 years",
    "sửa cv",
    "chỉnh sửa cv",
    "review cv",
    "góp ý cv",
    "cần sửa gì",
    "tại sao khó",
    "hỏi những gì",
    "hỏi kinh nghiệm",
    "khóa học",
    "khoá học",
    "lộ trình học",
    "tuyển học viên",
    "em đang tìm",
    "mình đang tìm",
    "em muốn tìm",
    "mình muốn tìm",
    "xin thực tập",
    "tìm chỗ thực tập",
    "em chào anh",
]

DEFAULT_GITHUB_REPOS = ["awesome-jobs/vietnam"]


def build_adhoc_queries(keyword: str) -> list[str]:
    """Generate targeted TP.HCM / Tây Ninh / Long An job queries for an ad-hoc /scan keyword."""
    kw = keyword.strip()
    return [
        f'("tuyển dụng" OR "tuyển" OR "hiring") ("intern" OR "thực tập" OR "fresher") {kw} {LOCATION_QUERY_CLAUSE}',
        f'site:linkedin.com/jobs/view ("intern" OR "fresher") {kw} ("Ho Chi Minh" OR "Tây Ninh" OR "Long An" OR "Vietnam")',
        f'(site:topdev.vn OR site:itviec.com OR site:ybox.vn OR site:glints.com/vn) ("intern" OR "thực tập" OR "fresher") {kw} {LOCATION_QUERY_CLAUSE}',
        f'site:facebook.com ("tuyển dụng" OR "tuyển") ("intern" OR "thực tập" OR "fresher") {kw} ("HCM" OR "Hồ Chí Minh" OR "Tây Ninh" OR "Long An")',
    ]


@dataclass
class AppConfig:
    """Application settings loaded from environment variables."""

    db_path: Path = field(default_factory=lambda: BOT_ROOT_DIR / "data" / "jobs.db")
    rss_feeds: list[str] = field(default_factory=list)
    search_provider: str = "auto"  # auto | serper | tavily | google_cse | none
    search_queries: list[str] = field(default_factory=lambda: list(DEFAULT_SEARCH_QUERIES))
    search_max_results: int = 10
    search_date_restrict: str = "w1"  # d1 | w1 | m1

    enable_github_vn_jobs: str = "auto"  # auto | true | false
    github_jobs_repos: list[str] = field(default_factory=lambda: list(DEFAULT_GITHUB_REPOS))
    github_token: str = ""
    enable_jd_enrich: str = "auto"  # auto | true | false
    max_job_age_days: int = 45

    vietnam_only: bool = True
    allowed_locations: list[str] = field(default_factory=lambda: list(DEFAULT_ALLOWED_LOCATIONS))
    allow_remote_vn: bool = True

    serper_api_key: str = ""
    tavily_api_key: str = ""
    google_cse_api_key: str = ""
    google_cse_cx: str = ""

    ai_provider: str = "auto"  # auto | gemini | openai | none
    gemini_api_key: str = ""
    gemini_model: str = "gemini-flash-lite-latest"
    openai_api_key: str = ""
    openai_model: str = "gpt-4o-mini"

    candidate_profile: str = (
        "Sinh viên/Fresher IT định hướng Công nghệ phần mềm & Backend, "
        "tìm việc tại TP. Hồ Chí Minh, Tây Ninh hoặc Long An"
    )
    min_ai_score: int = 5
    request_timeout_seconds: int = 20

    level_keywords: list[str] = field(default_factory=lambda: list(DEFAULT_LEVEL_KEYWORDS))
    domain_keywords: list[str] = field(default_factory=lambda: list(DEFAULT_DOMAIN_KEYWORDS))
    senior_title_keywords: list[str] = field(default_factory=lambda: list(DEFAULT_SENIOR_TITLE_KEYWORDS))
    exclude_keywords: list[str] = field(default_factory=lambda: list(DEFAULT_EXCLUDE_KEYWORDS))

    def target_locations_label(self) -> str:
        """Human-readable label of allowed regions for AI prompts."""
        if not self.allowed_locations or "all" in self.allowed_locations:
            return "Việt Nam" if self.vietnam_only else "Mọi khu vực"
        labels_map = {
            "hcm": "TP. Hồ Chí Minh",
            "tay_ninh": "Tây Ninh",
            "tây ninh": "Tây Ninh",
            "long_an": "Long An",
            "long an": "Long An",
            "hn": "Hà Nội",
            "dn": "Đà Nẵng",
        }
        names = []
        for code in self.allowed_locations:
            key = code.strip().lower()
            label = labels_map.get(key, code.strip())
            if label and label not in names:
                names.append(label)
        base = ", ".join(names)
        if self.allow_remote_vn:
            return f"{base} (hoặc Remote tại Việt Nam)"
        return f"{base} (chỉ nhận làm tại khu vực này)"

    @classmethod
    def from_env(cls, env_path: Path | None = None) -> "AppConfig":
        """Build AppConfig from .env and process environment variables."""
        load_dotenv(env_path)

        db_raw = (
            os.getenv("JOB_DB_PATH", "").strip()
            or os.getenv("BOT_DB_PATH", "").strip()
        )
        db_path = Path(db_raw) if db_raw else (BOT_ROOT_DIR / "data" / "jobs.db")

        queries_env = os.getenv("SEARCH_QUERIES", "").strip()
        search_queries = (
            [q.strip() for q in queries_env.split("||") if q.strip()]
            if queries_env
            else list(DEFAULT_SEARCH_QUERIES)
        )

        raw_locs = os.getenv("JOB_ALLOWED_LOCATIONS")
        if raw_locs is None:
            allowed_locations = list(DEFAULT_ALLOWED_LOCATIONS)
        elif raw_locs.strip().lower() in {"", "all", "*"}:
            allowed_locations = []
        else:
            allowed_locations = [x.lower() for x in _split_csv(raw_locs)]

        extra_excludes = _split_csv(os.getenv("EXTRA_EXCLUDE_KEYWORDS"))
        extra_domains = _split_csv(os.getenv("EXTRA_DOMAIN_KEYWORDS"))
        gh_repos = _split_csv(os.getenv("GITHUB_JOBS_REPOS")) or list(DEFAULT_GITHUB_REPOS)

        return cls(
            db_path=db_path,
            rss_feeds=_split_csv(os.getenv("GOOGLE_ALERTS_RSS_URLS")),
            search_provider=os.getenv("SEARCH_PROVIDER", "auto").strip().lower(),
            search_queries=search_queries,
            search_max_results=int(os.getenv("SEARCH_MAX_RESULTS", "10")),
            search_date_restrict=os.getenv("SEARCH_DATE_RESTRICT", "w1").strip(),
            enable_github_vn_jobs=os.getenv("ENABLE_GITHUB_VN_JOBS", "auto").strip().lower(),
            github_jobs_repos=gh_repos,
            github_token=os.getenv("GITHUB_TOKEN", "").strip(),
            enable_jd_enrich=os.getenv("ENABLE_JD_ENRICH", "auto").strip().lower(),
            max_job_age_days=int(os.getenv("MAX_JOB_AGE_DAYS", "45")),
            vietnam_only=_parse_bool(os.getenv("JOB_VIETNAM_ONLY"), default=True),
            allowed_locations=allowed_locations,
            allow_remote_vn=_parse_bool(os.getenv("JOB_ALLOW_REMOTE_VN"), default=True),
            serper_api_key=os.getenv("SERPER_API_KEY", "").strip(),
            tavily_api_key=os.getenv("TAVILY_API_KEY", "").strip(),
            google_cse_api_key=os.getenv("GOOGLE_CSE_API_KEY", "").strip(),
            google_cse_cx=os.getenv("GOOGLE_CSE_CX", "").strip(),
            ai_provider=os.getenv("AI_PROVIDER", "auto").strip().lower(),
            gemini_api_key=os.getenv("GEMINI_API_KEY", "").strip(),
            gemini_model=os.getenv("GEMINI_MODEL", "gemini-flash-lite-latest").strip(),
            openai_api_key=os.getenv("OPENAI_API_KEY", "").strip(),
            openai_model=os.getenv("OPENAI_MODEL", "gpt-4o-mini").strip(),
            candidate_profile=os.getenv(
                "CANDIDATE_PROFILE",
                "Sinh viên/Fresher IT định hướng Công nghệ phần mềm & Backend, "
                "tìm việc tại TP. Hồ Chí Minh, Tây Ninh hoặc Long An",
            ).strip(),
            min_ai_score=int(os.getenv("MIN_AI_SCORE", "5")),
            request_timeout_seconds=int(os.getenv("REQUEST_TIMEOUT_SECONDS", "20")),
            domain_keywords=list(DEFAULT_DOMAIN_KEYWORDS) + extra_domains,
            exclude_keywords=list(DEFAULT_EXCLUDE_KEYWORDS) + extra_excludes,
        )
