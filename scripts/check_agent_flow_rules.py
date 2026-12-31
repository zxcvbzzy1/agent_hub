"""检查 import-linter 查不到的分层规则。在 agent_flow 目录运行。"""
from __future__ import annotations

import ast
import re
import sys
from pathlib import Path

INNER_LAYERS = ("domain", "application")
MONGO_OPERATOR = re.compile(r"\$[a-z][A-Za-z]*")


def mongo_operators(path: Path, tree: ast.AST) -> list[str]:
    """domain 和 application 里不能拼 MongoDB 查询，应在 application/ports 里写成有名字的方法。"""
    return [f"{path}:{node.lineno}: 查询语句 {node.value} 只能写在 infra" for node in ast.walk(tree)
            if isinstance(node, ast.Constant) and isinstance(node.value, str) and MONGO_OPERATOR.fullmatch(node.value)]


def main() -> int:
    problems = []
    for layer in INNER_LAYERS:
        for path in sorted(Path(layer).rglob("*.py")):
            problems += mongo_operators(path, ast.parse(path.read_text(encoding="utf-8")))
    print("\n".join(problems) or "查询语句只在 infra")
    return bool(problems)


if __name__ == "__main__":
    sys.exit(main())
