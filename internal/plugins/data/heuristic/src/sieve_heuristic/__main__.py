from __future__ import annotations

import json
import sys


LLM_PHRASES = [
    "you're absolutely right",
    "as an ai language model",
    "delve into",
    "tapestry of",
    "in today's fast-paced world",
]

SPAM_PHRASES = [
    "penis enlargement",
    "work from home and earn",
    "limited time offer",
    "click here",
    "act now",
]


def score_text(content: str) -> dict[str, object]:
    lowered = content.lower()
    explanation: list[str] = []
    penalty = 0

    for phrase in LLM_PHRASES:
        if phrase in lowered:
            explanation.append(f"matched_llm_phrase:{phrase}")
            penalty += 14000

    for phrase in SPAM_PHRASES:
        if phrase in lowered:
            explanation.append(f"matched_spam_phrase:{phrase}")
            penalty += 24000

    score = max(0, 65535 - penalty)
    return {
        "score": score,
        "explanation": explanation,
    }


def handle_request(payload: dict[str, object]) -> dict[str, object]:
    op = payload.get("op")
    if op == "describe":
        return {
            "name": "heuristic",
            "version": "0.1.0",
            "description": "Phrase-based heuristic scorer for common LLM cliches and spam phrases.",
            "supports": ["describe", "score_batch"],
            "requires_model": False,
            "tags": ["heuristic", "text", "llm", "spam"],
        }
    if op == "score_batch":
        items = payload.get("items", [])
        results = []
        for item in items:
            content = str(item.get("content", ""))
            scored = score_text(content)
            results.append(
                {
                    "id": item.get("id"),
                    "score": scored["score"],
                    "explanation": scored["explanation"],
                }
            )
        return {"results": results}
    return {"error": f"unsupported op: {op}"}


def main() -> None:
    try:
        payload = json.load(sys.stdin)
        response = handle_request(payload)
    except Exception as exc:  # pragma: no cover - defensive plugin boundary
        response = {"error": str(exc)}
    json.dump(response, sys.stdout)


if __name__ == "__main__":
    main()
