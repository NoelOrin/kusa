#!/usr/bin/env bash
# 管理 benchmark-data 分支上的性能基准历史：保存每次通过检查的结果，供后续运行作为前三次参考。
# 用法:
#   scripts/benchmark-history.sh fetch <output-file>
#   scripts/benchmark-history.sh save <result-json>
# 需要已配置可读写 origin 的 git 检出；fetch 在分支不存在时输出空历史 {}。
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
remote_branch=benchmark-data
history_file=history.json
max_records=30

# branch_exists: 0 存在，1 不存在，其他为查询失败（网络/权限等）。
branch_exists() {
  set +e
  git ls-remote --exit-code --heads origin "${remote_branch}" >/dev/null 2>&1
  local rc=$?
  set -e
  case "${rc}" in
    0) return 0 ;;
    2) return 1 ;;
    *) return "${rc}" ;;
  esac
}

fetch_history() {
  local out="${1:?用法: benchmark-history.sh fetch <output-file>}"
  mkdir -p "$(dirname "${out}")"
  if branch_exists; then
    git fetch -q origin "${remote_branch}:refs/remotes/origin/${remote_branch}"
    if git cat-file -e "refs/remotes/origin/${remote_branch}:${history_file}" 2>/dev/null; then
      git show "refs/remotes/origin/${remote_branch}:${history_file}" > "${out}"
    else
      printf '{}\n' > "${out}"
    fi
  else
    # 不能放在 fi 之后取 $?：if 条件为假且无 else 时整个 if 的退出码是 0。
    local rc=$?
    if [[ "${rc}" -eq 1 ]]; then
      printf '{}\n' > "${out}"
      return 0
    fi
    echo "benchmark-history: 查询 ${remote_branch} 分支失败" >&2
    return "${rc}"
  fi
}

save_result() {
  local result="${1:?用法: benchmark-history.sh save <result-json>}"
  git config user.name "github-actions[bot]"
  git config user.email "41898282+github-actions[bot]@users.noreply.github.com"

  local attempt
  for attempt in 1 2 3 4 5; do
    if branch_exists; then
      git fetch -q origin "${remote_branch}:refs/remotes/origin/${remote_branch}"
      git checkout -q -B "${remote_branch}" "refs/remotes/origin/${remote_branch}"
    else
      local rc=$?
      if [[ "${rc}" -ne 1 ]]; then
        echo "benchmark-history: 查询 ${remote_branch} 分支失败" >&2
        return "${rc}"
      fi
      # 首次记录：创建孤立分支，只提交 history.json。
      git checkout -q --orphan "${remote_branch}"
      git rm -rq --cached . >/dev/null 2>&1 || true
      rm -f "${history_file}"
    fi

    python3 "${script_dir}/benchmark-report.py" append \
      --history "${history_file}" --result "${result}" --keep "${max_records}"
    git add "${history_file}"
    if git diff --cached --quiet; then
      return 0
    fi
    git commit -q -m "chore(benchmark): record benchmark result"
    if git push -q origin "HEAD:refs/heads/${remote_branch}"; then
      return 0
    fi
    sleep $((attempt * 2))
  done
  echo "benchmark-history: 写入 ${remote_branch} 分支失败" >&2
  return 1
}

cmd="${1:?用法: benchmark-history.sh <fetch|save> ...}"
shift
case "${cmd}" in
  fetch) fetch_history "$@" ;;
  save) save_result "$@" ;;
  *) echo "benchmark-history: 未知子命令 ${cmd}" >&2; exit 2 ;;
esac
