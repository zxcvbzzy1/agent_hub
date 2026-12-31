#!/usr/bin/env bash
# 修改 proto/ 后运行，重新生成两边的代码。
# 需要 buf、protoc-gen-go、protoc-gen-go-grpc，以及装有 grpcio-tools 的 Python（用 PYTHON 指定）。
set -euo pipefail
cd "$(dirname "$0")/.."
python="${PYTHON:-python3}"

buf lint
buf generate

# 把目录映射成 gen/agentflow/v1，生成的代码才能用 gen.agentflow.v1 导入自己。
rm -rf agent_flow/gen/agentflow
mkdir -p agent_flow/gen/agentflow/v1
"$python" -m grpc_tools.protoc -Igen/agentflow/v1=proto/agentflow/v1 \
  --python_out=agent_flow --pyi_out=agent_flow --grpc_python_out=agent_flow proto/agentflow/v1/*.proto
touch agent_flow/gen/__init__.py agent_flow/gen/agentflow/__init__.py agent_flow/gen/agentflow/v1/__init__.py
