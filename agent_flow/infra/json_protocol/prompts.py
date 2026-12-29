"""JSON 方式的输出格式说明。"""

REACT_FORMAT = """## 输出格式
用 JSON 严格按以下格式回复：
{
  "think": "你的思考过程",
  "tool_calls": [
    {
      "tool_name": "工具名",
      "arguments": {"参数名": "参数值"},
      "reasoning": "为什么调用这个工具"
    }
  ],
  "is_finished": false
}

## 任务完成时输出
{
  "think": "...",
  "tool_calls": [],
  "is_finished": true,
  "finish_reason": "完成原因",
  "final": "最终结果(string)"
}"""

PLAN_FORMAT = """只输出 JSON，不要输出其他文本。严格输出格式：
{
  "steps": [
    {
      "step_id": "1",
      "title": "步骤标题",
      "instruction": "步骤执行说明",
      "executor_id": "可用 executor_id",
      "depends_on": []
    }
  ]
}"""

REPLAN_FORMAT = """只输出 JSON，不要输出其他文本。输出格式：
{
  "action": "continue",
  "reason": "无需调整"
}

replan 时输出：
{
  "action": "replan",
  "reason": "需要补充步骤",
  "steps": [
    {
      "step_id": "E",
      "title": "补充步骤",
      "instruction": "步骤执行说明",
      "executor_id": "可用 executor_id",
      "depends_on": ["依赖的step_id"]
    }
  ]
}"""

EXPLORATION_FORMAT = """需要工具时只输出如下 JSON，工具结果会在下一轮上下文中提供：
{
  "think": "需要澄清或查找的信息",
  "tool_calls": [{"tool_name": "工具名", "arguments": {}, "reasoning": "调用原因"}],
  "is_finished": false
}
获得足够信息后，严格按前述计划格式输出。不要把 tool_calls 与 steps/action 混在同一响应中。"""
