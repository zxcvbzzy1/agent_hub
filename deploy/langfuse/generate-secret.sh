#!/usr/bin/env bash
# 生成 Langfuse 的密码文件。只运行一次：换掉密钥后，已有数据无法解密。
set -euo pipefail
OUT="${1:-secret.yaml}"
[ -e "$OUT" ] && { echo "$OUT 已存在，没有覆盖" >&2; exit 1; }
umask 077
h() { openssl rand -hex "$1"; }
PG=$(h 24); RD=$(h 24); S3=$(h 24)
cat > "$OUT" <<EOF
apiVersion: v1
kind: Secret
type: Opaque
metadata:
  name: langfuse
stringData:
  salt: "$(h 32)"
  encryption-key: "$(h 32)"
  nextauth-secret: "$(h 32)"
  postgresql-password: "$PG"
  POSTGRES_USER: "postgres"
  POSTGRES_PASSWORD: "$PG"
  POSTGRES_DB: "langfuse"
  USERDB_USER: "langfuse"
  USERDB_PASSWORD: "$PG"
  clickhouse-password: "$(h 24)"
  redis-password: "$RD"
  default: "$RD"
  s3-user: "langfuse"
  s3-password: "$S3"
  seaweedfs_s3_config: |
    {"identities":[{"name":"langfuse","credentials":[{"accessKey":"langfuse","secretKey":"$S3"}],"actions":["Admin","Read","Write","List","Tagging"]}]}
EOF
echo "已生成 $OUT，请妥善备份，不要提交到 git"
