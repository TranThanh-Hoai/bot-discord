"""Google Alerts (Atom) and standard RSS 2.0 feed collector."""

from __future__ import annotations

import logging
import xml.etree.ElementTree as ET

import requests
from bs4 import BeautifulSoup

from models import JobPost, unwrap_google_redirect

logger = logging.getLogger(__name__)

DEFAULT_HEADERS = {
    "User-Agent": "InternFresherJobBot/1.0 (+https://github.com/local/job-bot)"
}


def _strip_html(raw_html: str) -> str:
    if not raw_html:
        return ""
    soup = BeautifulSoup(raw_html, "html.parser")
    return " ".join(soup.get_text(" ", strip=True).split())


def _find_child_text(element: ET.Element, names: tuple[str, ...]) -> str:
    for child in element:
        local_name = child.tag.split("}")[-1].lower()
        if local_name in names and child.text:
            return child.text.strip()
    return ""


def _extract_atom_link(entry: ET.Element) -> str:
    for child in entry:
        local_name = child.tag.split("}")[-1].lower()
        if local_name == "link":
            href = (child.attrib.get("href") or "").strip()
            if href:
                return href
            if child.text and child.text.strip():
                return child.text.strip()
    return ""


def parse_feed_xml(xml_text: str, feed_url: str = "") -> list[JobPost]:
    """Parse Atom (Google Alerts) or RSS 2.0 XML content into JobPost objects."""
    root = ET.fromstring(xml_text)
    root_name = root.tag.split("}")[-1].lower()
    posts: list[JobPost] = []

    if root_name == "feed":
        for child in root:
            if child.tag.split("}")[-1].lower() != "entry":
                continue
            title = _strip_html(_find_child_text(child, ("title",)))
            raw_link = _extract_atom_link(child)
            url = unwrap_google_redirect(raw_link)
            snippet = _strip_html(_find_child_text(child, ("content", "summary")))
            published = _find_child_text(child, ("published", "updated"))
            if url and title:
                posts.append(
                    JobPost(
                        title=title,
                        url=url,
                        snippet=snippet,
                        source="rss:google_alerts",
                        published_at=published,
                        query=feed_url,
                    )
                )
        return posts

    for item in root.findall(".//item"):
        title = _strip_html(_find_child_text(item, ("title",)))
        raw_link = _find_child_text(item, ("link",))
        url = unwrap_google_redirect(raw_link)
        snippet = _strip_html(_find_child_text(item, ("description", "summary")))
        published = _find_child_text(item, ("pubdate", "published", "updated"))
        if url and title:
            posts.append(
                JobPost(
                    title=title,
                    url=url,
                    snippet=snippet,
                    source="rss:feed",
                    published_at=published,
                    query=feed_url,
                )
            )
    return posts


def collect_rss_jobs(
    feed_urls: list[str],
    timeout_seconds: int = 20,
) -> list[JobPost]:
    """Fetch and parse all configured RSS/Atom feed URLs."""
    results: list[JobPost] = []
    for feed_url in feed_urls:
        try:
            resp = requests.get(
                feed_url,
                headers=DEFAULT_HEADERS,
                timeout=timeout_seconds,
            )
            resp.raise_for_status()
            posts = parse_feed_xml(resp.text, feed_url=feed_url)
            logger.info("RSS feed fetched %d items from %s", len(posts), feed_url)
            results.extend(posts)
        except (requests.RequestException, ET.ParseError) as exc:
            logger.warning("Failed to fetch/parse RSS feed %s: %s", feed_url, exc)
    return results
