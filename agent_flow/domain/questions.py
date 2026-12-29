"""向用户提问的规则：规范化问题，校验回答。"""
from __future__ import annotations

from typing import Any


def normalize_questions(questions: Any) -> list[dict[str, Any]]:
    """Canonical IDs belong to the server, not the model or the browser."""
    if not isinstance(questions, list) or not 1 <= len(questions) <= 3:
        raise ValueError("每次必须提供 1～3 个问题")
    result = []
    for index, raw in enumerate(questions, 1):
        if not isinstance(raw, dict):
            raise ValueError("问题必须是对象")
        question = raw.get("question")
        kind = raw.get("type", "single")
        if (not isinstance(question, str) or not question.strip() or not isinstance(kind, str) or
                kind not in {"single", "multiple", "text"}):
            raise ValueError("问题必须包含非空题干及有效题型")
        options = raw.get("options", [])
        if not isinstance(options, list):
            raise ValueError("备选项必须是数组")
        if kind == "text":
            if options:
                raise ValueError("纯文本题不能包含备选项")
        elif not 2 <= len(options) <= 4:
            raise ValueError("选择题必须提供 2～4 个备选项")
        if any(not isinstance(o, str) or not o.strip() or o.strip() == "其他" for o in options):
            raise ValueError("备选项必须是非空文本，“其他”由系统追加")
        labels = [o.strip() for o in options]
        if len(set(labels)) != len(labels):
            raise ValueError("备选项不能重复")
        choices = [{"id": f"o{i}", "label": label} for i, label in enumerate(labels, 1)]
        if kind != "text":
            choices.append({"id": "other", "label": "其他"})
        result.append({"id": f"q{index}", "question": question.strip(), "type": kind, "options": choices})
    return result


def validate_question_answers(questions, answers) -> list[dict[str, Any]]:
    if not isinstance(answers, list) or len(answers) != len(questions):
        raise ValueError("请回答全部问题")
    by_id = {}
    for answer in answers:
        if not isinstance(answer, dict) or not isinstance(answer.get("question_id"), str):
            raise ValueError("答案缺少问题 ID")
        if answer["question_id"] in by_id:
            raise ValueError("同一问题不能重复回答")
        by_id[answer["question_id"]] = answer
    if set(by_id) != {q["id"] for q in questions}:
        raise ValueError("答案与原问题不匹配")
    result = []
    for question in questions:
        answer = by_id[question["id"]]
        selected = answer.get("selected_option_ids", [])
        text = answer.get("text", "")
        if not isinstance(text, str) or not isinstance(selected, list) or any(not isinstance(v, str) for v in selected):
            raise ValueError("答案格式无效")
        text = text.strip()
        choices = {option["id"]: option["label"] for option in question["options"]}
        if len(selected) != len(set(selected)) or any(v not in choices for v in selected):
            raise ValueError("答案包含重复或不存在的选项")
        if question["type"] == "text":
            if selected or not text:
                raise ValueError("纯文本题必须填写回答，不能选择选项")
        else:
            if not selected or (question["type"] == "single" and len(selected) != 1):
                raise ValueError("请选择有效数量的选项")
            if "other" in selected and not text:
                raise ValueError("选择“其他”时必须填写内容")
            if "other" not in selected and text:
                raise ValueError("补充文本仅用于“其他”选项")
        ordered = [key for key in choices if key in selected]
        result.append({"question_id": question["id"], "question": question["question"],
                       "selected_option_ids": ordered, "selected_options": [choices[key] for key in ordered],
                       "text": text})
    return result
