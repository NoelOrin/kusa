#!/usr/bin/env bash
# 运行 benchmark/ 下的基准测试并写入原始输出文件。
# 用法: scripts/benchmark-run.sh <output-file>
# 可用环境变量: BENCH_COUNT（默认 5）、BENCH_TIME（默认 300ms）
set -euo pipefail

out="${1:?用法: benchmark-run.sh <output-file>}"
count="${BENCH_COUNT:-5}"
benchtime="${BENCH_TIME:-300ms}"

go test -run '^$' -bench '^Benchmark' -benchmem -benchtime="${benchtime}" -count="${count}" ./benchmark | tee "${out}"
