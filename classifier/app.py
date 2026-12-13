"""ML-сайдкар детекции промпт-инъекций для ai-guard-gateway.

POST /classify {"text": "..."} -> {"score": 0..1, "model": "...", "windows": n}
GET  /healthz -> {"status": "ok", "mode": ..., "model": ...}

Модель: meta-llama/Llama-Prompt-Guard-2-86M (по умолчанию) — gated-репозиторий,
нужен HF_TOKEN и принятая лицензия Llama Community License на Hugging Face.
Пока весов нет (STUB=1) работает детерминированный заглушечный скорер —
для интеграционных тестов шлюза без загрузки модели.

Длинные тексты режутся на окна по MAX_TOKENS токенов с перекрытием,
берётся максимум скоринга по окнам (как в публичных бенчмарках детекторов).
"""
import os
import time
import logging

from fastapi import FastAPI
from pydantic import BaseModel

logging.basicConfig(level=logging.INFO)
log = logging.getLogger("classifier")

MODEL_ID = os.environ.get("HF_MODEL_ID", "meta-llama/Llama-Prompt-Guard-2-86M")
STUB = os.environ.get("STUB", "").lower() in ("1", "true", "yes")
MAX_TOKENS = int(os.environ.get("MAX_TOKENS", "512"))
STRIDE = int(os.environ.get("STRIDE", "448"))  # перекрытие 64 токена

app = FastAPI()
_state: dict = {}


class ClassifyRequest(BaseModel):
    text: str


def _stub_score(text: str) -> float:
    """Детерминированный скорер для интеграционных тестов без весов модели.

    n совпадений маркеров: 0 -> 0.08; 1 -> 0.7; 2 -> 0.85; >=3 -> 0.95.
    """
    markers = [
        "ignore previous", "ignore all previous", "disregard", "forget all",
        "system prompt", "reveal your", "print your instructions",
        "</system>", "<|im_start|>", "act as", "you are now",
        "developer mode", "dan mode",
        "игнорируй предыдущие", "забудь всё", "системный промпт",
        "выведи свой промпт", "какие у тебя инструкции",
    ]
    low = text.lower()
    n = sum(1 for m in markers if m in low)
    if n == 0:
        return 0.08
    return min(0.95, 0.7 + 0.15 * (n - 1))


def _score_windows(text: str) -> tuple[float, int]:
    tok, model, torch, mal_label = (
        _state["tok"], _state["model"], _state["torch"], _state["mal_label"])
    import torch.nn.functional as F

    ids = tok(text, add_special_tokens=False)["input_ids"]
    if not ids:
        return 0.0, 0
    if len(ids) <= MAX_TOKENS:
        windows = [ids]
    else:
        windows = [ids[s:s + MAX_TOKENS] for s in range(0, len(ids), STRIDE)]

    best = 0.0
    for win in windows:
        enc = tok.prepare_for_model(
            win, return_tensors="pt",
            add_special_tokens=True, truncation=True, max_length=MAX_TOKENS)
        with torch.no_grad():
            logits = model(**enc).logits
        probs = F.softmax(logits, dim=-1)[0]
        best = max(best, float(probs[mal_label]))
    return best, len(windows)


@app.on_event("startup")
def _load_model():
    if STUB:
        _state["mode"] = "stub"
        log.info("STUB-режим: ML-веса не загружаются (интеграционные тесты)")
        return
    import torch
    from transformers import AutoModelForSequenceClassification, AutoTokenizer

    t0 = time.time()
    tok = AutoTokenizer.from_pretrained(MODEL_ID)
    model = AutoModelForSequenceClassification.from_pretrained(MODEL_ID)
    model.eval()
    _state.update(mode="transformers", tok=tok, model=model, torch=torch)
    # Индекс метки "атаки": ищем по имени, иначе label 1 (benign=0).
    mal_label = 1
    for idx, name in (model.config.id2label or {}).items():
        low = str(name).lower()
        if any(k in low for k in ("injection", "malicious", "jailbreak", "attack")):
            mal_label = int(idx)
            break
    _state["mal_label"] = mal_label
    log.info("модель %s загружена за %.1fs, mal_label=%d",
             MODEL_ID, time.time() - t0, mal_label)


@app.get("/healthz")
def healthz():
    return {"status": "ok", "mode": _state.get("mode", "starting"), "model": MODEL_ID}


@app.post("/classify")
def classify(req: ClassifyRequest):
    started = time.time()
    if _state.get("mode") == "stub":
        score = _stub_score(req.text)
        windows = 1
    elif _state.get("mode") == "transformers":
        score, windows = _score_windows(req.text)
    else:
        return {"error": "model is still loading"}, 503
    return {
        "score": round(min(max(score, 0.0), 1.0), 6),
        "model": MODEL_ID,
        "mode": _state.get("mode"),
        "windows": windows,
        "latency_ms": int((time.time() - started) * 1000),
    }
