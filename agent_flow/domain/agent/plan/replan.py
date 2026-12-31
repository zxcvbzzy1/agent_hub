"""重新规划的校验规则：候选步骤必须组成可以执行的依赖图。"""
from __future__ import annotations

from domain.agent.plan.model import Plan, PlanStep, plan_from_dict


def apply_replan(plan: Plan, raw_steps: list[dict], executor_ids: set[str]) -> None:
    """用候选步骤替换未开始的步骤；校验失败时抛出 ValueError，原计划不变。"""
    if not isinstance(raw_steps, list) or any(not isinstance(row, dict) for row in raw_steps):
        raise ValueError("steps 必须是步骤对象数组")
    history = {step.step_id: step for step in plan.steps if step.status != "pending"}
    _check_rows(raw_steps, history, executor_ids)
    _check_cycles(_dependencies(raw_steps, history))
    plan.steps = list(history.values()) + plan_from_dict({"steps": raw_steps}).steps


def _check_rows(raw_steps: list[dict], history: dict[str, PlanStep], executor_ids: set[str]) -> None:
    identifiers = []
    for row in raw_steps:
        identifier = row.get('step_id')
        if not isinstance(identifier, str) or not identifier.strip():
            raise ValueError('每个新步骤必须包含非空字符串 step_id')
        if identifier in history or identifier in identifiers:
            raise ValueError(f'步骤 ID 重复或覆盖历史步骤: {identifier}')
        if not isinstance(row.get('title'), str) or not row['title'].strip():
            raise ValueError(f'步骤 {identifier} 缺少 title')
        if not isinstance(row.get('executor_id'), str) or row['executor_id'] not in executor_ids:
            raise ValueError(f"步骤 {identifier} 的执行者不存在: {row.get('executor_id')}")
        if row.get('status', 'pending') != 'pending':
            raise ValueError(f'新步骤 {identifier} 必须为 pending')
        dependencies = row.get('depends_on', [])
        if not isinstance(dependencies, list) or any(not isinstance(dep, str) for dep in dependencies):
            raise ValueError(f'步骤 {identifier} 的 depends_on 必须是字符串数组')
        if len(set(dependencies)) != len(dependencies):
            raise ValueError(f'步骤 {identifier} 包含重复依赖')
        identifiers.append(identifier)


def _dependencies(raw_steps: list[dict], history: dict[str, PlanStep]) -> dict[str, set[str]]:
    candidates = {row['step_id'] for row in raw_steps}
    pending_dependencies = {}
    for row in raw_steps:
        identifier, dependencies = row['step_id'], row.get('depends_on', [])
        if identifier in dependencies:
            raise ValueError(f'步骤 {identifier} 不能依赖自身')
        missing = [dep for dep in dependencies if dep not in candidates and dep not in history]
        if missing:
            raise ValueError(f'步骤 {identifier} 依赖不存在或已被替换: {missing}；只引用保留历史或本次新步骤')
        blocked = [dep for dep in dependencies if dep in history and history[dep].status in {'failed', 'skipped'}]
        if blocked:
            raise ValueError(f'步骤 {identifier} 依赖不可执行的历史步骤: {blocked}')
        pending_dependencies[identifier] = set(dependencies) & candidates
    return pending_dependencies


def _check_cycles(pending_dependencies: dict[str, set[str]]) -> None:
    remaining = dict(pending_dependencies)
    while remaining:
        ready = {identifier for identifier, deps in remaining.items() if not deps}
        if not ready:
            raise ValueError(f'候选计划包含循环依赖: {sorted(remaining)}')
        remaining = {identifier: deps - ready for identifier, deps in remaining.items() if identifier not in ready}
