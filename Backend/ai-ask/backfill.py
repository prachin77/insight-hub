import logging
import requests

from qdrant_db import get_points_count
from redis_server import embed_blog_document

log = logging.getLogger(__name__)


def _fetch_all_blogs(backend_url: str) -> list[dict]:
    try:
        resp = requests.get(f"{backend_url.rstrip('/')}/blogs", timeout=60)
        if resp.status_code != 200:
            log.warning(f"Backfill: GET /blogs returned {resp.status_code}")
            return []
        body = resp.json()
        data = body.get("data")
        if isinstance(data, list):
            return data
        if isinstance(data, dict):
            return data.get("blogs", []) or []
        return []
    except Exception as e:
        log.warning(f"Backfill: failed to fetch blogs: {e}")
        return []


def backfill_if_empty(backend_url: str) -> None:
    if not backend_url:
        log.warning("Backfill skipped: BACKEND_URL is empty")
        return

    count = get_points_count()
    if count > 0:
        log.info(f"✅ Qdrant has {count} points — skipping embedding backfill")
        return

    blogs = _fetch_all_blogs(backend_url)
    if not blogs:
        log.info("Backfill: no blogs in Firestore yet")
        return

    log.info(f"🔄 Backfilling embeddings for {len(blogs)} blog(s) into Qdrant...")
    embedded = 0
    for blog in blogs:
        embed_id = (blog.get("embed_id") or "").strip()
        content = (blog.get("blog_content") or "").strip()
        title = (blog.get("title") or "Untitled").strip()
        if not embed_id or not content:
            continue
        try:
            n = embed_blog_document(embed_id, content, title)
            embedded += 1
            log.info(f"  embedded: {title[:50]} ({n} chunks)")
        except Exception as e:
            log.error(f"  failed: {title[:50]} — {e}")

    log.info(f"✅ Backfill complete: {embedded}/{len(blogs)} blogs embedded")
