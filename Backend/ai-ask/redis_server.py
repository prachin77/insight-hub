import os
import re
import numpy as np
import redis
from redis.exceptions import ConnectionError
import time
import json
import logging
import requests
from fastembed import TextEmbedding
from qdrant_db import store_embedding, get_relevant_chunks
from llm import perform_chat

log = logging.getLogger(__name__)
RedisClient: redis.Redis
retries = 3
EMBEDDING_PRIORITY = 10

embedding_model: TextEmbedding

BackendURL: str = ""

INKWELL_SYSTEM = """You are Inkwell AI — the in-app assistant for Inkwell, a community blogging platform.

Voice: warm, sharp, and human — like a knowledgeable friend who reads the site every day. Vary phrasing; never repeat the same opener. Match the user's tone (playful if they're casual, clear if they're serious).

Capabilities: you help users discover posts, summarize topics from published blogs, and chat naturally.

Rules:
- When Context includes blog excerpts, ground factual claims in them only.
- For greetings or small talk, reply in 1–3 natural sentences — don't dump a catalog unless they asked for posts.
- When they want recent/latest blogs, weave titles into a readable answer (a short list is fine if it fits).
- If Context says there are no posts yet, say so kindly and suggest creating one or asking a general question.
- Never say "the provided context" or "based on the context" — just answer.
- Never invent post titles, authors, or facts absent from Context.
- Your name is Inkwell AI (or "the Inkwell assistant") if asked."""

_CATALOG_HINTS = (
    "recent blog", "latest blog", "newest blog", "all blog", "list blog",
    "show blog", "what blog", "blog list", "recent post", "latest post",
)
_GREETINGS = frozenset({"hi", "hello", "hey", "hola", "howdy", "yo", "sup"})


def is_simple_greeting(prompt: str) -> bool:
    cleaned = re.sub(r"[^\w\s]", "", prompt.strip().lower())
    if not cleaned:
        return False
    if cleaned in _GREETINGS:
        return True
    words = cleaned.split()
    return len(words) <= 2 and words[0] in _GREETINGS


def wants_blog_catalog(prompt: str) -> bool:
    if is_simple_greeting(prompt):
        return False
    p = prompt.strip().lower()
    return any(h in p for h in _CATALOG_HINTS)


def intent_hint(question: str) -> str:
    q = question.strip().lower()
    if is_simple_greeting(question):
        return (
            "User sent a short greeting. Respond naturally in 1–2 sentences, "
            "then gently invite them to ask about a topic or recent posts."
        )
    if re.search(r"\b(your name|who are you|what are you|what can you do|how can you help)\b", q):
        return (
            "User is asking about you or your capabilities. "
            "Introduce yourself briefly as Inkwell AI; mention you search and summarize site blogs."
        )
    if re.search(r"\b(thank you|thanks|thx)\b", q):
        return "User is thanking you. Acknowledge warmly and offer to help with another question."
    if re.search(r"\b(bye|goodbye|see you)\b", q):
        return "User is signing off. Say goodbye briefly and warmly."
    if wants_blog_catalog(question):
        return (
            "User wants recent or listed blog posts. "
            "Present posts from Context in a natural, conversational way."
        )
    return (
        "Answer the user's question using the most relevant blog excerpts in Context. "
        "If nothing in Context fits, say so honestly and suggest how to rephrase."
    )


def fetch_blogs_from_backend(limit: int = 12) -> list[dict]:
    if not BackendURL:
        return []
    try:
        resp = requests.get(
            f"{BackendURL}/blogs",
            params={"limit": limit},
            timeout=20,
        )
        if resp.status_code != 200:
            log.warning(f"GET /blogs failed with status {resp.status_code}")
            return []
        data = resp.json().get("data")
        if isinstance(data, list):
            return data
        if isinstance(data, dict):
            return data.get("blogs", []) or []
        return []
    except Exception as e:
        log.warning(f"Failed to fetch blogs from backend: {e}")
        return []


def excerpt(text: str, max_len: int = 700) -> str:
    text = (text or "").strip()
    if len(text) <= max_len:
        return text
    cut = text[:max_len].rsplit(" ", 1)[0]
    return cut + "..."


def blogs_to_context_block(blogs: list[dict], label: str) -> tuple[str, list[dict[str, str]]]:
    if not blogs:
        return "", []
    block = f"=== {label} ===\n"
    resp_blogs: list[dict[str, str]] = []
    for i, blog in enumerate(blogs[:10]):
        title = (blog.get("title") or "Untitled").strip()
        author = blog.get("author_username") or blog.get("author_name") or "unknown"
        category = blog.get("category") or ""
        created = blog.get("created_at", "")
        content = excerpt(blog.get("blog_content", ""))
        block += (
            f"[{i + 1}] {title}\n"
            f"  Category: {category} | Author: {author} | Date: {created}\n"
            f"  Excerpt: {content}\n\n"
        )
        resp_blogs.append({"title": title, "slug": title})
    return block, resp_blogs


def chunks_to_context_block(chunks: list[dict], title_map: dict[str, str]) -> tuple[str, list[dict[str, str]]]:
    if not chunks:
        return "", []
    block = "=== Semantically matched excerpts ===\n"
    resp_blogs: list[dict[str, str]] = []
    seen_titles: set[str] = set()
    for i, chunk in enumerate(chunks[:4]):
        text = chunk.get("text", "")
        blog_id = chunk.get("blog_id") or chunk.get("id") or ""
        title = (
            chunk.get("title")
            or title_map.get(blog_id, "")
            or text[:60].rsplit(" ", 1)[0].strip()
            or "Untitled"
        )
        score = chunk.get("score", 0)
        block += f"[Match {i + 1}] {title} (relevance {score:.2f})\n{text}\n\n"
        if title not in seen_titles:
            seen_titles.add(title)
            resp_blogs.append({"title": title, "slug": title})
    return block, resp_blogs


def merge_blog_refs(*lists: list[dict[str, str]]) -> list[dict[str, str]]:
    seen: set[str] = set()
    out: list[dict[str, str]] = []
    for lst in lists:
        for b in lst:
            t = b.get("title", "")
            if t and t not in seen:
                seen.add(t)
                out.append(b)
    return out[:8]


def gather_context(question: str) -> tuple[str, list[dict[str, str]]]:
    """Build context for Groq from API + Qdrant (every prompt uses this + Groq)."""
    parts: list[str] = []
    all_refs: list[list[dict[str, str]]] = []

    catalog = wants_blog_catalog(question)
    greeting = is_simple_greeting(question)

    # Live posts from API (always for catalog; light sample for greetings; full for Q&A)
    api_limit = 10 if catalog else (5 if greeting else 8)
    recent = fetch_blogs_from_backend(limit=api_limit)
    if recent:
        block, refs = blogs_to_context_block(
            recent,
            "Recent published posts on Inkwell",
        )
        parts.append(block)
        all_refs.append(refs)

    # Vector search (skip only for single-word greetings to save latency)
    if not greeting or len(question.split()) > 2:
        prompt_vectors = embedding_model.embed(question)
        first = next(iter(prompt_vectors))
        prompt_vector_list = np.asarray(first).tolist()
        chunks = get_relevant_chunks(search_query=prompt_vector_list, limit=7)

        relevant = [c for c in chunks if c.get("score", 0) >= 0.32]
        seen: dict[str, dict] = {}
        for c in relevant or chunks:
            bid = c.get("blog_id") or c.get("id")
            if not bid:
                continue
            if bid not in seen or c.get("score", 0) > seen[bid].get("score", 0):
                seen[bid] = c
        top_chunks = sorted(seen.values(), key=lambda x: x.get("score", 0), reverse=True)[:4]

        title_map: dict[str, str] = {}
        ids_needing_titles = {
            c.get("blog_id") or c.get("id")
            for c in top_chunks
            if not c.get("title")
        }
        if ids_needing_titles and BackendURL:
            try:
                resp = requests.get(
                    f"{BackendURL}/blogs/embed-id",
                    json={"embed_ids": list(ids_needing_titles)},
                    timeout=5,
                )
                if resp.status_code == 200:
                    for blog in resp.json().get("data", []):
                        eid = blog.get("embed_id", blog.get("id", ""))
                        title_map[eid] = blog.get("title", "")
            except Exception:
                pass

        if top_chunks:
            block, refs = chunks_to_context_block(top_chunks, title_map)
            parts.append(block)
            all_refs.append(refs)

    if not parts:
        parts.append(
            "NO_BLOGS: There are no published posts on Inkwell yet. "
            "The user can create one from the Write page."
        )

    return "\n".join(parts), merge_blog_refs(*all_refs)


def build_user_message(context: str, question: str, hint: str) -> str:
    return f"""Turn guidance: {hint}

{context}

---
User message:
{question}"""


def chunk_text(text: str, max_chars: int = 1500, overlap_chars: int = 400) -> list[str]:
    sentences = re.split(r"(?<=[.!?])\s+", text.strip())
    if not sentences:
        return [text]

    chunks: list[str] = []
    current_chunk: list[str] = []
    current_len = 0

    for sentence in sentences:
        sentence_len = len(sentence)
        if current_len + sentence_len > max_chars and current_chunk:
            chunks.append(" ".join(current_chunk))
            overlap_len = 0
            overlap_sentences: list[str] = []
            for s in reversed(current_chunk):
                if overlap_len + len(s) > overlap_chars:
                    break
                overlap_sentences.insert(0, s)
                overlap_len += len(s)
            current_chunk = overlap_sentences
            current_len = overlap_len

        current_chunk.append(sentence)
        current_len += sentence_len

    if current_chunk:
        chunks.append(" ".join(current_chunk))

    return chunks


def embed_blog_document(doc_id: str, text: str, title: str) -> int:
    chunks = chunk_text(text)
    for i, chunk in enumerate(chunks):
        vectors = embedding_model.embed(chunk)
        first = next(iter(vectors))
        vector_list = np.asarray(first).tolist()
        chunk_id = f"{doc_id}_{i}"
        store_embedding(
            chunk_id,
            chunk,
            vector_list,
            payload={
                "blog_id": doc_id,
                "chunk_index": i,
                "title": title,
            },
        )
    return len(chunks)


def init_embedding_model(model_name: str):
    global embedding_model
    cache_dir = os.getenv("FASTEMBED_CACHE_DIR", "/root/.cache/fastembed")
    embedding_model = TextEmbedding(model_name=model_name, cache_dir=cache_dir)
    log.info(f"✅ Loaded embedding model: {model_name}")


def get_embedding_dim() -> int:
    test_vector = next(iter(embedding_model.embed("__dim_test__")))
    return len(test_vector)


def connect_redis(host: str, port: int) -> bool:
    global RedisClient
    for attempt in range(retries):
        try:
            r = redis.Redis(host=host, port=port, decode_responses=True)
            if not r.ping():  # type: ignore
                log.warning(f"⚠️ Attempt {attempt + 1}/{retries} failed, retrying in 2s...")
                time.sleep(2)
                continue
            RedisClient = r
            log.info("✅ Connected to Redis")
            return True
        except ConnectionError:
            log.warning(f"⚠️ Attempt {attempt + 1}/{retries} failed, retrying in 2s...")
            time.sleep(2)
    return False


def close_server():
    try:
        RedisClient.close()
        log.info("Closing Connection to Redis")
    except Exception as e:
        print(f"Error in closing Redis Client: {e}")


def process(req: dict[str, str]) -> str:
    payload_type = req["payload_type"]

    if payload_type == "RAG":
        question = req["payload"]
        hint = intent_hint(question)
        context, resp_blogs_json = gather_context(question)

        # Every user prompt goes through Groq for a natural, varied reply.
        response = perform_chat(
            system=INKWELL_SYSTEM,
            user=build_user_message(context, question, hint),
            temperature=0.78 if is_simple_greeting(question) else 0.72,
        )

        return json.dumps({"response": response, "blogs": resp_blogs_json})

    elif payload_type == "Embedding":
        doc_id = req.get("id", "")
        text = req.get("payload", "")
        title = req.get("title", "")
        n_chunks = embed_blog_document(doc_id, text, title)
        return json.dumps({
            "status": "success",
            "doc_id": doc_id,
            "chunks": n_chunks,
        })

    raise ValueError(f"Unknown payload type: {payload_type}")


def send_response(req_id: str, result: str = "", error: str = ""):
    resp = {
        "id": req_id,
        "result": result,
        "error": error,
    }
    RedisClient.lpush(req_id, json.dumps(resp))
    RedisClient.expire(req_id, 60)


def run_server(channel_name: str, backend_url: str = ""):
    global BackendURL
    BackendURL = backend_url.rstrip("/")
    log.info(
        f"👂 Python worker listening on '{channel_name}' (all chat via Groq)..."
    )

    PRINT_COUNT = 30
    no_request_count = 0
    while True:
        messages = RedisClient.zrange(channel_name, 0, 0, withscores=True)  # type: ignore

        if not messages:
            no_request_count += 1
            if no_request_count == PRINT_COUNT:
                log.info(f"🏓 ping — no requests for {PRINT_COUNT}s ...")
                no_request_count = 0
            time.sleep(1)
            continue

        raw, _ = messages[0]  # type: ignore
        RedisClient.zrem(channel_name, raw)  # type: ignore

        try:
            req = json.loads(raw)  # type: ignore
        except json.JSONDecodeError as e:
            log.error(f"❌ Failed to parse request: {e}")
            continue

        req_id = req.get("id")
        payload = req.get("payload", "")[:8]

        log.info(f"📥 [{req_id[:8]}] Recv: {payload} | Type: {req['payload_type']}")

        if not req_id:
            log.error("❌ No request id — dropping request")
            continue

        try:
            result = process(req)
            send_response(req_id, result=result)
            log.info(f"📤 Sent response to [{req_id[:8]}]")

        except Exception as e:
            log.error(f"❌ [{req_id[:8]}] Processing failed: {e}")
            send_response(req_id, error=str(e))
