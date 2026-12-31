#!/usr/bin/env bash
# 检查 agent_flow 的分层、代码风格和文件大小。PYTHON 指定装有 requirements-dev.txt 的 Python。
set -euo pipefail
cd "$(dirname "$0")/../agent_flow"
python="${PYTHON:-python3}"
bin="$(dirname "$("$python" -c 'import sys; print(sys.executable)')")"

PYTHONPATH=. "$bin/lint-imports"
"$python" ../scripts/check_agent_flow_rules.py
"$bin/ruff" check .
# 函数不超过 80 行，文件不超过 800 行，生成的代码除外。
"$python" -m lizard -l python -L 80 -C 1000 -a 1000 -w -x "./gen/*" .
find . -name '*.py' -not -path './gen/*' -exec wc -l {} + | awk '$2 != "total" && $1 > 800 { print "超过 800 行: " $2; bad = 1 } END { exit bad }'
