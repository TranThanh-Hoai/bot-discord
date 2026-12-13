"""Search API collectors supporting Serper, Tavily, and Google Custom Search."""

from __future__ import annotations

import logging
from typing import Callable

import requests

from config import AppConfig
from models import JobPost

logger = logging.getLogger(__name__)

SERPER_URL = "https://google.serper.dev/search"
TAVILY_URL = "https://api.tavily.com/search"
GOOGLE_CSE_URL = "https://www.googleapis.com/customsearch/v1"

SERPER_TBS_MAP = {
    "d1": "qdr:d",
    "w1": "qdr:w",
    "m1": "qdr:m",
}

TAVILY_DAYS_MAP = {
    "d1": 1,
    "w1": 7,
    "m1": 30,
}


def resolve_search_provider(config: AppConfig) -> str:
    """Determine which search provider to use based on config and available keys."""
    if config.search_provider in {"none", "off", "disabled"}:
        return "none"
    if config.search_provider in {"serper", "tavily", "google_cse"}:
        return config.search_provider
    if config.serper_api_key:
        return "serper"
    if config.tavily_api_key:
        return "tavily"
    if config.google_cse_api_key and config.google_cse_cx:
        return "google_cse"
    return "none"


def _search_serper(query: str, config: AppConfig) -> list[JobPost]:
    payload: dict[str, object] = {
        "q": query,
        "num": min(max(config.search_max_results, 1), 20),
        "gl": "vn",
        "hl": "vi",
    }
    tbs = SERPER_TBS_MAP.get(config.search_date_restrict)
    if tbs:
        payload["tbs"] = tbs

    resp = requests.post(
        SERPER_URL,
        headers={
            "X-API-KEY": config.serper_api_key,
            "Content-Type": "application/json",
        },
        json=payload,
        timeout=config.request_timeout_seconds,
    )
    resp.raise_for_status()
    data = resp.json()

    posts: list[JobPost] = []
    for item in data.get("organic", []):
        link = (item.get("link") or "").strip()
        title = (item.get("title") or "").strip()
        if not link or not title:
            continue
        posts.append(
            JobPost(
                title=title,
                url=link,
                snippet=(item.get("snippet") or "").strip(),
                source="search:serper",
                published_at=(item.get("date") or "").strip(),
                query=query,
            )
        )
    return posts


def _search_tavily(query: str, config: AppConfig) -> list[JobPost]:
    payload = {
        "api_key": config.tavily_api_key,
        "query": query,
        "search_depth": "basic",
        "max_results": min(max(config.search_max_results, 1), 20),
        "days": TAVILY_DAYS_MAP.get(config.search_date_restrict, 7),
    }
    resp = requests.post(
        TAVILY_URL,
        json=payload,
        timeout=config.request_timeout_seconds,
    )
    resp.raise_for_status()
    data = resp.json()

    posts: list[JobPost] = []
    for item in data.get("results", []):
        link = (item.get("url") or "").strip()
        title = (item.get("title") or "").strip()
        if not link or not title:
            continue
        posts.append(
            JobPost(
                title=title,
                url=link,
                snippet=(item.get("content") or "").strip(),
                source="search:tavily",
                published_at=(item.get("published_date") or "").strip(),
                query=query,
            )
        )
    return posts


def _search_google_cse(query: str, config: AppConfig) -> list[JobPost]:
    params = {
        "key": config.google_cse_api_key,
        "cx": config.google_cse_cx,
        "q": query,
        "num": min(max(config.search_max_results, 1), 10),
    }
    if config.search_date_restrict in {"d1", "w1", "m1"}:
        params["dateRestrict"] = config.search_date_restrict

    resp = requests.get(
        GOOGLE_CSE_URL,
        params=params,
        timeout=config.request_timeout_seconds,
    )
    resp.raise_for_status()
    data = resp.json()

    posts: list[JobPost] = []
    for item in data.get("items", []):
        link = (item.get("link") or "").strip()
        title = (item.get("title") or "").strip()
        if not link or not title:
            continue
        posts.append(
            JobPost(
                title=title,
                url=link,
                snippet=(item.get("snippet") or "").strip(),
                source="search:google_cse",
                published_at="",
                query=query,
            )
        )
    return posts


SEARCH_HANDLERS: dict[str, Callable[[str, AppConfig], list[JobPost]]] = {
    "serper": _search_serper,
    "tavily": _search_tavily,
    "google_cse": _search_google_cse,
}


def collect_search_api_jobs(config: AppConfig) -> list[JobPost]:
    """Run configured search queries against the selected Search API provider."""
    provider = resolve_search_provider(config)
    if provider == "none":
        logger.info("No Search API configured; skipping search collector.")
        return []

    handler = SEARCH_HANDLERS.get(provider)
    if not handler:
        logger.warning("Unsupported search provider: %s", provider)
        return []

    results: list[JobPost] = []
    for query in config.search_queries:
        try:
            posts = handler(query, config)
            logger.info("Search (%s) fetched %d results for: %s", provider, len(posts), query)
            results.extend(posts)
        except requests.RequestException as exc:
            logger.warning("Search (%s) failed for query '%s': %s", provider, query, exc)
    return results
