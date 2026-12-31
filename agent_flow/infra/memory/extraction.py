"""Structured extraction over an OpenAI-compatible connection."""
import json

from openai import AsyncOpenAI

from domain.memory.long.document import CONSOLIDATION_PROMPT
from domain.memory.long.processing import STRUCTURES
from domain.memory.long.prompts import COMMON_EXTRACTION, EXTRACTION_PROMPTS, EXTRACTION_VERSION, MERGE_PROMPT

MAX_OUTPUT_TOKENS = 16000


class LLMExtractionAdapter:
    def __init__(self, *, model: str, base_url: str, api_key: str, max_tokens: int):
        self.model, self.base_url, self._api_key = model, base_url, api_key
        self.max_tokens = min(max_tokens, MAX_OUTPUT_TOKENS)

    def ready(self):
        return bool(self._api_key)

    async def consolidate(self, sections, memories, *, token_budget, compact=False):
        patch, _model = await self._json(CONSOLIDATION_PROMPT, {
            "sections": sections, "memories": memories, "document_token_budget": token_budget, "compact": compact})
        return patch

    async def _json(self, prompt, payload):
        if not self.ready():
            raise ValueError("未配置提取模型的 api_key，请检查 agent_flow.yaml")
        # A per-request client avoids sharing clients across event loops.
        async with AsyncOpenAI(api_key=self._api_key, base_url=self.base_url, timeout=120, max_retries=0) as client:
            response = await client.chat.completions.create(
                model=self.model, stream=False, max_tokens=self.max_tokens, response_format={"type": "json_object"},
                messages=[{"role": "system", "content": prompt},
                          {"role": "user", "content": json.dumps(payload, ensure_ascii=False)}])
        if response.choices[0].finish_reason != "stop":
            raise ValueError("提取响应不完整")
        value = json.loads(response.choices[0].message.content or "")
        if not isinstance(value, dict):
            raise ValueError("提取响应须为 JSON 对象")
        return value, response.model

    async def extract(self, category, candidates):
        schema = json.dumps(STRUCTURES[category].model_json_schema(), ensure_ascii=False)
        prompt = f"{COMMON_EXTRACTION}\n{EXTRACTION_PROMPTS[category]}\nstructure JSON Schema: {schema}"
        value, model = await self._json(prompt, {"category": category, "candidates": candidates})
        return {"memories": value["memories"], "model": model, "prompt_version": EXTRACTION_VERSION}

    async def equivalent(self, category, left, right):
        value, _ = await self._json(MERGE_PROMPT, {"category": category, "left": left, "right": right})
        if type(value.get("equivalent")) is not bool:
            raise ValueError("归并判断必须返回布尔值")
        return value["equivalent"]
