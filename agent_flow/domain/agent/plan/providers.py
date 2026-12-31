"""计划相关的上下文来源。"""
from __future__ import annotations

from domain.context.providers import ContextProvider


class AvailableExecutorsProvider(ContextProvider):
    """可用执行者能力说明，供 PlanAgent 选择合适 executor。"""
    name = "available_executors"

    def get(self, state: dict) -> list[str]:
        executors = state.get("executors", {})
        if not executors:
            return ["## 可用执行者\n当前没有可用执行者。"]

        parts = ["## 可用执行者"]
        for executor_id, executor in executors.items():
            name = executor.get("name") or executor_id
            description = executor.get("description") or ""

            line = f"- executor_id: {executor_id}; name: {name}"
            if description:
                line += f"; description: {description}"
            parts.append(line)

        return ["\n".join(parts)]


class ExecutorStatusProvider(ContextProvider):
    """当前可用执行者状态，供 PlanAgent 规划和编排。"""
    name = "executors"

    def get(self, state: dict) -> list[str]:
        executors = state.get("executors", {})
        if not executors:
            return ["## 执行者状态\n当前没有可用执行者。"]

        parts = ["## 执行者状态"]
        for executor_id, executor in executors.items():
            name = executor.get("name", executor_id)
            is_finished = executor.get("is_finished", False)
            recent_result = executor.get("final") or executor.get("finish_reason") or ""
            status = "finished" if is_finished else "available"
            line = f"- executor_id: {executor_id}; name: {name}; status: {status}"
            if recent_result:
                line += f"; recent_result: {recent_result}"
            parts.append(line)

        return ["\n".join(parts)]


class PlanObservationProvider(ContextProvider):
    """输出当前计划和已完成/失败步骤的 result_observation，供 replan 和 summary 使用。"""
    name = "plan_observations"

    def get(self, state: dict) -> list[str]:
        steps = state.get("plan", {}).get("steps", [])
        observed_steps = [
            step for step in steps
            if step.get("status") in {"done", "failed", "skipped"}
        ]
        if not steps:
            return []

        parts = ["## 当前计划"]
        for step in steps:
            parts.append(
                f"- [{step.get('step_id')}] {step.get('title')} "
                f"status={step.get('status')} executor_id={step.get('executor_id')} "
                f"depends_on={step.get('depends_on', [])}\n"
                f"  instruction: {step.get('instruction', '')}\n"
                f"  result_observation: {step.get('result_observation', '')}"
            )

        parts.extend(["", "## 计划执行观察"])
        if not observed_steps:
            parts.append("暂无已完成、失败或跳过的步骤观察。")
            return ["\n".join(parts)]

        for step in observed_steps:
            result_observation = (
                step.get("result_observation")
                or step.get("status_reason")
                or ""
            )
            parts.append(
                f"- [{step.get('step_id')}] {step.get('title')} "
                f"status={step.get('status')} executor_id={step.get('executor_id')}\n"
                f"  result_observation: {result_observation}"
            )
        return ["\n".join(parts)]



class PlanStepPromptProvider(ContextProvider):
    """构造发送给 ReACT executor 的单步任务上下文。"""
    name = "plan_step_prompt"

    def get(self, state: dict) -> list[str]:
        step = state.get("current_step")
        if not step:
            return []

        step_id, title = step.get("step_id", ""), step.get("title", "")
        instruction, depends_on = step.get("instruction", ""), step.get("depends_on", [])

        dependency_observations = []
        for plan_step in state.get("plan", {}).get("steps", []):
            result_observation = plan_step.get("result_observation", "")
            if plan_step.get("step_id") in depends_on and result_observation:
                dependency_observations.append(
                    f"- [{plan_step.get('step_id')}] {plan_step.get('title')}: "
                    f"{result_observation}"
                )

        return [
            "\n".join([
                "你是一个严格执行当前计划步骤的agent，请根据以下信息完成当前步骤：",
                "当前计划步骤：",
                f"- step_id: {step_id}",
                f"- title: {title}",
                f"- instruction: {instruction}",
                f"- depends_on: {depends_on}",
                "",
                "依赖步骤观察结果：",
                "\n".join(dependency_observations) if dependency_observations else "无",
                "",
                "请严格只完成当前步骤，完成后直接给出这一步的结果。",
            ])
        ]


class DelegatesProvider(ContextProvider):
    """主智能体可以请来协助的智能体。没有可选对象时不输出。"""
    name = "delegates"

    def get(self, state: dict) -> list[str]:
        delegates = state.get("delegates") or []
        if not delegates:
            return []
        parts = ["## 可以请来协助的智能体"]
        for item in delegates:
            line = f"- agent_id: {item['agent_id']}; name: {item['name']}"
            if item.get("description"):
                line += f"; description: {item['description']}"
            if item.get("required"):
                line += "; 用户点名，必须请它参与"
            parts.append(line)
        return ["\n".join(parts)]


class ChildConversationsProvider(ContextProvider):
    """当前会话已经派发的子会话。没有时不输出。"""
    name = "child_conversations"

    def get(self, state: dict) -> list[str]:
        children = state.get("child_conversations") or []
        if not children:
            return []
        parts = ["## 已经派发的子会话"]
        for item in children:
            status = "running" if item.get("running") else "idle"
            parts.append(f"- conversation_id: {item['conversation_id']}; title: {item['title']}; status: {status}")
        return ["\n".join(parts)]
