#!/usr/bin/env bash
# 将 internal/app 的 E2E 测试按固定顺序均匀切分到多个并行 CI job。
# 用法: scripts/go-test-e2e-shard.sh <shard-index:0-based> <shard-count>
set -euo pipefail

shard="${1:?missing shard index}"
count="${2:?missing shard count}"
pkg=./internal/app

tests=()
while IFS= read -r name; do
  tests+=("$name")
done < <(go test -list '^TestE2E' "$pkg" | grep '^TestE2E' | sort)
selected=()
for ((i = shard; i < ${#tests[@]}; i += count)); do
  selected+=("${tests[i]}")
done

if ((${#selected[@]} == 0)); then
  echo "shard ${shard}/${count}: no E2E tests"
  exit 0
fi

pattern="^($(IFS='|'; echo "${selected[*]}"))$"
echo "shard ${shard}/${count}: ${#selected[@]} tests"
go test -run "$pattern" "$pkg"
