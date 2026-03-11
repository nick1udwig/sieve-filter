from __future__ import annotations

import json
import math
import os
import re
import sys
from collections import Counter
from typing import Iterable


TOKEN_RE = re.compile(r"[a-z0-9']+")
DEFAULT_THRESHOLD = 32768


def tokenize(text: str) -> list[str]:
    return TOKEN_RE.findall(text.lower())


def label_from_record(record: dict[str, object]) -> str | None:
    label = str(record.get("label", "")).lower()
    if label in {"good", "bad"}:
        return label
    target_score = record.get("target_score")
    if isinstance(target_score, int):
        return "good" if target_score >= DEFAULT_THRESHOLD else "bad"
    if isinstance(target_score, float):
        return "good" if int(target_score) >= DEFAULT_THRESHOLD else "bad"
    return None


def load_jsonl(path: str) -> list[dict[str, object]]:
    records: list[dict[str, object]] = []
    with open(path, "r", encoding="utf-8") as handle:
        for line in handle:
            line = line.strip()
            if not line:
                continue
            records.append(json.loads(line))
    return records


def logsumexp_pair(a: float, b: float) -> float:
    if a > b:
        return a + math.log1p(math.exp(b - a))
    return b + math.log1p(math.exp(a - b))


def train_model(records: Iterable[dict[str, object]]) -> dict[str, object]:
    token_counts = {
        "good": Counter(),
        "bad": Counter(),
    }
    document_counts = {
        "good": 0,
        "bad": 0,
    }
    token_totals = {
        "good": 0,
        "bad": 0,
    }
    vocabulary: set[str] = set()

    for record in records:
        label = label_from_record(record)
        if label not in {"good", "bad"}:
            continue
        document_counts[label] += 1
        tokens = tokenize(str(record.get("content", "")))
        token_counts[label].update(tokens)
        token_totals[label] += len(tokens)
        vocabulary.update(tokens)

    if document_counts["good"] == 0 or document_counts["bad"] == 0:
        raise ValueError("training data must include both good and bad labels")

    return {
        "version": "0.1.0",
        "document_counts": document_counts,
        "token_totals": token_totals,
        "token_counts": {
            "good": dict(token_counts["good"]),
            "bad": dict(token_counts["bad"]),
        },
        "vocabulary_size": len(vocabulary),
    }


def resolve_model_file(model_path: str) -> str:
    if os.path.isdir(model_path):
        return os.path.join(model_path, "model.json")
    return model_path


def load_model(model_path: str) -> dict[str, object]:
    path = resolve_model_file(model_path)
    with open(path, "r", encoding="utf-8") as handle:
        return json.load(handle)


def score_text(model: dict[str, object], content: str) -> dict[str, object]:
    tokens = tokenize(content)
    if not tokens:
        return {"score": DEFAULT_THRESHOLD, "explanation": ["no_tokens"]}

    document_counts = model["document_counts"]
    token_totals = model["token_totals"]
    token_counts = model["token_counts"]
    vocabulary_size = max(int(model["vocabulary_size"]), 1)
    total_documents = int(document_counts["good"]) + int(document_counts["bad"])

    log_scores = {}
    per_token_deltas = []
    for label in ("good", "bad"):
        prior = math.log(int(document_counts[label]) / total_documents)
        total_tokens = int(token_totals[label])
        counts = token_counts[label]
        token_log_prob = prior
        for token in tokens:
            token_count = int(counts.get(token, 0))
            token_log_prob += math.log((token_count + 1) / (total_tokens + vocabulary_size))
        log_scores[label] = token_log_prob

    normalizer = logsumexp_pair(log_scores["good"], log_scores["bad"])
    probability_good = math.exp(log_scores["good"] - normalizer)

    good_counts = token_counts["good"]
    bad_counts = token_counts["bad"]
    for token in set(tokens):
        good_count = int(good_counts.get(token, 0))
        bad_count = int(bad_counts.get(token, 0))
        good_weight = math.log((good_count + 1) / (int(token_totals["good"]) + vocabulary_size))
        bad_weight = math.log((bad_count + 1) / (int(token_totals["bad"]) + vocabulary_size))
        per_token_deltas.append((abs(good_weight - bad_weight), token, good_weight - bad_weight))

    per_token_deltas.sort(reverse=True)
    explanation = []
    for _, token, delta in per_token_deltas[:5]:
        direction = "good" if delta >= 0 else "bad"
        explanation.append(f"token:{token}:{direction}")

    score = max(0, min(65535, int(round(probability_good * 65535))))
    return {"score": score, "explanation": explanation}


def evaluate(model: dict[str, object], records: Iterable[dict[str, object]], threshold: int) -> dict[str, float]:
    total = 0
    true_positive = 0
    true_negative = 0
    false_positive = 0
    false_negative = 0

    for record in records:
        label = label_from_record(record)
        if label not in {"good", "bad"}:
            continue
        total += 1
        scored = score_text(model, str(record.get("content", "")))
        predicted_good = int(scored["score"]) >= threshold
        actual_good = label == "good"
        if predicted_good and actual_good:
            true_positive += 1
        elif predicted_good and not actual_good:
            false_positive += 1
        elif not predicted_good and actual_good:
            false_negative += 1
        else:
            true_negative += 1

    if total == 0:
        return {"count": 0.0}

    precision = true_positive / max(true_positive + false_positive, 1)
    recall = true_positive / max(true_positive + false_negative, 1)
    false_positive_rate = false_positive / max(false_positive + true_negative, 1)
    accuracy = (true_positive + true_negative) / total
    return {
        "count": float(total),
        "accuracy": accuracy,
        "precision": precision,
        "recall": recall,
        "false_positive_rate": false_positive_rate,
    }


def handle_train(payload: dict[str, object]) -> dict[str, object]:
    train_path = str(payload.get("train_path", ""))
    test_path = str(payload.get("test_path", ""))
    output_dir = str(payload.get("output_dir", ""))
    if not train_path or not output_dir:
        return {"error": "train requires train_path and output_dir"}

    train_records = load_jsonl(train_path)
    model = train_model(train_records)
    os.makedirs(output_dir, exist_ok=True)
    model_path = os.path.join(output_dir, "model.json")
    with open(model_path, "w", encoding="utf-8") as handle:
        json.dump(model, handle, indent=2)

    metrics = {}
    if test_path:
        test_records = load_jsonl(test_path)
        metrics = evaluate(model, test_records, DEFAULT_THRESHOLD)

    return {
        "model_path": model_path,
        "metrics": metrics,
    }


def handle_score_batch(payload: dict[str, object]) -> dict[str, object]:
    model_path = str(payload.get("model_path", ""))
    if not model_path:
        return {"error": "score_batch requires model_path"}
    model = load_model(model_path)
    results = []
    for item in payload.get("items", []):
        scored = score_text(model, str(item.get("content", "")))
        results.append(
            {
                "id": item.get("id"),
                "score": scored["score"],
                "explanation": scored["explanation"],
            }
        )
    return {"results": results}


def handle_eval(payload: dict[str, object]) -> dict[str, object]:
    model_path = str(payload.get("model_path", ""))
    input_path = str(payload.get("input_path", ""))
    threshold = int(payload.get("threshold", DEFAULT_THRESHOLD))
    if not model_path or not input_path:
        return {"error": "eval requires model_path and input_path"}
    model = load_model(model_path)
    records = load_jsonl(input_path)
    return {
        "metrics": evaluate(model, records, threshold),
    }


def handle_request(payload: dict[str, object]) -> dict[str, object]:
    op = payload.get("op")
    if op == "describe":
        return {
            "name": "naive-bayes",
            "version": "0.1.0",
            "description": "Trainable multinomial naive Bayes text scorer.",
            "supports": ["describe", "score_batch", "train", "eval"],
            "requires_model": True,
            "tags": ["trainable", "text", "bayes"],
        }
    if op == "score_batch":
        return handle_score_batch(payload)
    if op == "train":
        return handle_train(payload)
    if op == "eval":
        return handle_eval(payload)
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
