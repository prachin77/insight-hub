import logging
from groq import Groq

log = logging.getLogger(__name__)

GroqClient: Groq
LLM_Mode: str

MAX_COMPLETION_TOKENS = 1024


def setup_llm(mode: str | None, api_key: str = "") -> None:
    if mode is None:
        raise Exception("AI_ASK_MODE cannot be None")

    global LLM_Mode
    LLM_Mode = mode

    global GroqClient
    if mode == "local":
        pass
    elif mode == "api":
        if api_key == "":
            raise Exception("(setup_llm) GROQ_API cannot be empty for API Mode for LLM Calls")
        GroqClient = Groq(api_key=api_key)
        return


def perform_llm_call(prompt: str) -> str:
    """Legacy single-message API; prefer perform_chat."""
    return perform_chat(
        system="You are a helpful assistant.",
        user=prompt,
    )


def perform_chat(system: str, user: str, temperature: float = 0.75) -> str:
    if LLM_Mode == "api":
        import time as _time

        est_input_tokens = (len(system) + len(user)) // 4
        log.info(
            f"📊 Groq chat | ~{est_input_tokens} input tokens | "
            f"temp={temperature} | max_out={MAX_COMPLETION_TOKENS}"
        )

        for attempt in range(3):
            try:
                completion = GroqClient.chat.completions.create(
                    model="openai/gpt-oss-120b",
                    messages=[
                        {"role": "system", "content": system},
                        {"role": "user", "content": user},
                    ],
                    temperature=temperature,
                    max_completion_tokens=MAX_COMPLETION_TOKENS,
                    top_p=0.92,
                    stream=True,
                )

                response = ""
                for chunk in completion:
                    delta = chunk.choices[0].delta
                    if delta and delta.content:
                        response += delta.content

                return response.strip() or "Sorry, I didn't get a response — try asking again."

            except Exception as e:
                err = str(e)
                if "413" in err or "rate_limit" in err.lower():
                    wait = 2**attempt
                    log.warning(
                        f"⚠️ Rate limit hit, retrying in {wait}s (attempt {attempt + 1}/3)..."
                    )
                    _time.sleep(wait)
                    continue
                raise

        raise Exception("LLM call failed after 3 retries due to rate limiting")

    elif LLM_Mode == "local":
        return "Local LLM mode is not configured yet."

    return ""
