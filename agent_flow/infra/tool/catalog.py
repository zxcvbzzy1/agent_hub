"""application.ports.ToolCatalog 的默认实现：加载内置工具，并登记到事件总线。"""
from __future__ import annotations

from infra.config import bus, factory


class EventToolCatalog:
    def load_builtin(self):
        # 导入即登记。顺序决定工具在提示词里的排列，不要调整。
        import infra.tool.builtin.ask_user  # noqa: F401
        import infra.tool.builtin.system  # noqa: F401
        import infra.tool.builtin.artifacts  # noqa: F401
        import infra.tool.builtin.deploy  # noqa: F401
        import infra.tool.builtin.file_tools  # noqa: F401
        import infra.tool.builtin.diff_editor  # noqa: F401
        import infra.tool.builtin.skill  # noqa: F401
        import infra.tool.builtin.delegate_agent  # noqa: F401
        import infra.tool.tools_attach_methods  # noqa: F401

    def configure_bash(self, *, danger_policy, auto_confirm):
        from infra.tool.builtin import system

        system.set_bash_settings(danger_policy=danger_policy, auto_confirm=auto_confirm)

    def register(self, tool):
        factory._build_and_register_list([tool], bus)

    def unregister(self, name):
        factory._specs.pop(name, None)

    def event_names(self, name):
        return factory.tool(name).all_event_names()
