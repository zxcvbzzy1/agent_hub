"""业务数据和 protobuf 消息之间的转换。"""
from __future__ import annotations

from typing import Any

from google.protobuf.json_format import MessageToDict, ParseDict
from google.protobuf.struct_pb2 import Struct
from google.protobuf.timestamp_pb2 import Timestamp

from gen.agentflow.v1 import catalog_pb2, run_pb2, skill_pb2, workspace_pb2

MODES = {"react": run_pb2.RUN_MODE_REACT, "plan": run_pb2.RUN_MODE_PLAN}
MODE_NAMES = {value: name for name, value in MODES.items()}
STATUSES = {name: run_pb2.RunStatus.Value(f"RUN_STATUS_{name.upper()}")
            for name in ("pending", "running", "finished", "failed", "cancelled")}
# 只在本机有意义的内容，不对外返回。
_LOCAL_FIELDS = frozenset({"workspace_path", "project_path", "work_path"})


def struct(value: dict[str, Any] | None) -> Struct:
    return ParseDict(_plain(value or {}), Struct())


def plain(value: Struct) -> dict[str, Any]:
    """Struct 里的数字都是浮点数，没有小数部分的还原成整数。"""
    return _integers(MessageToDict(value))


def _integers(value: Any) -> Any:
    if isinstance(value, dict):
        return {key: _integers(item) for key, item in value.items()}
    if isinstance(value, list):
        return [_integers(item) for item in value]
    return int(value) if isinstance(value, float) and value.is_integer() else value


def _plain(value: Any) -> Any:
    if isinstance(value, dict):
        return {str(key): _plain(item) for key, item in value.items() if key not in _LOCAL_FIELDS}
    if isinstance(value, (list, tuple, set, frozenset)):
        return [_plain(item) for item in value]
    if value is None or isinstance(value, (str, bool, int, float)):
        return value
    return str(value)


def timestamp(seconds: float | None) -> Timestamp | None:
    if not seconds:
        return None
    result = Timestamp()
    result.FromMicroseconds(round(seconds * 1_000_000))
    return result


def run_message(record: dict[str, Any]) -> run_pb2.Run:
    return run_pb2.Run(
        run_id=record["run_id"], status=STATUSES[record["status"]], mode=MODES[record["mode"]],
        lead_agent_id=record["lead_agent_id"], final=record.get("final") or "",
        finish_reason=record.get("finish_reason") or record.get("cancel_reason") or "", error=record.get("error") or "",
        error_code=record.get("error_code") or "", cancel_requested=bool(record.get("cancel_requested")),
        plan=struct(record.get("plan")), execution_health=struct(record.get("execution_health")),
        started_at=timestamp(record.get("started_at")), finished_at=timestamp(record.get("finished_at")))


def event_message(event: dict[str, Any]) -> run_pb2.RunEvent:
    return run_pb2.RunEvent(
        event_id=event["event_id"], name=event["name"], agent_id=event.get("agent_id") or "",
        execution_id=event.get("execution_id") or "", payload=struct(event.get("payload")),
        created_at=timestamp(event.get("created_at")))


def agent_message(record: dict[str, Any]) -> catalog_pb2.Agent:
    metadata = record.get("metadata") or {}
    return catalog_pb2.Agent(
        agent_id=record["agent_id"], name=record["name"], agent_type=record["agent_type"],
        context_id=record["context_id"], role_prompt=record.get("role_prompt") or "", metadata=struct(metadata),
        owner_user_id=metadata.get("owner_user_id") or "", builtin=bool(record.get("builtin")),
        tool_names=record.get("tool_names") or [], tool_fields=record.get("tool_fields") or [],
        created_at=timestamp(record.get("created_at")), updated_at=timestamp(record.get("updated_at")))


def skill_message(record: dict[str, Any]) -> skill_pb2.Skill:
    return skill_pb2.Skill(
        skill_id=record["id"], name=record["name"], description=record["description"], content=record["content"],
        tags=record["tags"], owner_id=record.get("owner_id") or "", builtin=bool(record.get("builtin")))


def file_message(record: dict[str, Any]) -> workspace_pb2.FileInfo:
    return workspace_pb2.FileInfo(
        path=record["path"], is_dir=record["is_dir"], size=record["size"],
        modified_at=timestamp(record["modified_at"]), sha256=record.get("sha256") or "")


def deployment_message(record: dict[str, Any]) -> workspace_pb2.Deployment:
    values = {key: record.get(key) or "" for key in (
        "deployment_id", "workspace_id", "run_id", "agent_id", "kind", "title", "url", "status", "command",
        "command_template", "entry", "error")}
    return workspace_pb2.Deployment(**values, port=record["port"], created_at=timestamp(record["created_at"]),
                                    last_seen=timestamp(record["last_seen"]))
