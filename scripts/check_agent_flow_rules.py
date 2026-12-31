"""检查 import-linter 查不到的规则。在 agent_flow 目录运行。

1. MongoDB 查询只能写在 infra。
2. domain.Ctx 的每组数据只由一处写入，Ctx 类型的参数统一命名为 c。
"""
from __future__ import annotations

import ast
import re
import sys
from collections.abc import Iterator
from pathlib import Path

LAYERS = ("domain", "application", "infra", "rpc", "bootstrap")
QUERY_FREE = ("domain", "application")
MONGO_OPERATOR = re.compile(r"\$[a-z][A-Za-z]*")
# Ctx 每组数据的唯一写入方，是目录或文件。
OWNERS = {"run": "application/runs/", "material": "application/execution/", "task": "domain/agent/agent.py",
          "plan": "domain/agent/plan/"}

Finding = tuple[int, str]


def mongo_operators(tree: ast.AST) -> Iterator[Finding]:
    for node in ast.walk(tree):
        if isinstance(node, ast.Constant) and isinstance(node.value, str) and MONGO_OPERATOR.fullmatch(node.value):
            yield node.lineno, f"查询语句 {node.value} 只能写在 infra，请在 application/ports 里写成有名字的方法"


def _is_ctx(node: ast.expr | None) -> bool:
    """变量 c，或者 agent.ctx 这样的属性。"""
    return isinstance(node, ast.Name) and node.id == "c" or isinstance(node, ast.Attribute) and node.attr == "ctx"


def _targets(node: ast.expr) -> Iterator[ast.expr]:
    if isinstance(node, (ast.Tuple, ast.List)):
        for item in node.elts:
            yield from _targets(item)
    else:
        yield node


def _written_groups(node: ast.AST) -> Iterator[str]:
    """c.组 = 值、c.组.字段 = 值，以及 replace(c, 组=值)。"""
    targets: list[ast.expr] = []
    if isinstance(node, ast.Assign):
        targets = [item for target in node.targets for item in _targets(target)]
    elif isinstance(node, (ast.AugAssign, ast.AnnAssign)):
        targets = [node.target]
    for target in targets:
        while isinstance(target, (ast.Attribute, ast.Subscript)):
            if isinstance(target, ast.Attribute) and _is_ctx(target.value):
                yield target.attr
            target = target.value
    if isinstance(node, ast.Call) and node.args and _is_ctx(node.args[0]):
        name = node.func.attr if isinstance(node.func, ast.Attribute) else getattr(node.func, "id", "")
        if name == "replace":
            yield from (item.arg for item in node.keywords if item.arg)


def ctx_writes(path: Path, tree: ast.AST) -> Iterator[Finding]:
    for node in ast.walk(tree):
        for group in _written_groups(node):
            owner = OWNERS.get(group)
            if owner and not path.as_posix().startswith(owner):
                yield node.lineno, f"Ctx.{group} 只能由 {owner} 写入"
        if isinstance(node, ast.arg) and node.annotation and ast.unparse(node.annotation) in {"Ctx", "Ctx | None"} \
                and node.arg != "c":
            yield node.lineno, f"Ctx 类型的参数必须命名为 c，现在是 {node.arg}"


def main() -> int:
    problems = []
    for layer in LAYERS:
        for path in sorted(Path(layer).rglob("*.py")):
            tree = ast.parse(path.read_text(encoding="utf-8"))
            found = list(ctx_writes(path, tree))
            if layer in QUERY_FREE:
                found += mongo_operators(tree)
            problems += [f"{path}:{line}: {text}" for line, text in found]
    print("\n".join(problems) or "查询语句只在 infra，Ctx 每组数据只有一处写入")
    return bool(problems)


if __name__ == "__main__":
    sys.exit(main())
