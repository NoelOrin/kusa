#!/usr/bin/env bash
# 根据 Conventional Commits 生成 GitHub Release 说明。
set -euo pipefail

tag="${1:?用法: release-notes.sh <tag> <channel>}"
channel="${2:-stable}"
repo="${GITHUB_REPOSITORY:-NoelOrin/kusa}"

prev=""
if git rev-parse -q --verify "${tag}^" >/dev/null 2>&1; then
  if [[ "$channel" == "alpha" ]]; then
    prev="$(git tag --merged "${tag}^" --list 'v*-alpha.*' --sort=-v:refname | head -n 1 || true)"
  else
    prev="$(git tag --merged "${tag}^" --list 'v*' --sort=-v:refname | grep -Ev -- '-alpha\.[0-9]+$' | head -n 1 || true)"
  fi
fi
range="$tag"
if [[ -n "$prev" ]]; then range="${prev}..${tag}"; fi

if [[ "$channel" == "alpha" ]]; then
  echo "> 开发版（alpha）预发布，可能包含不稳定改动。"
  echo
fi

breaking="" feats="" fixes="" perfs="" refactors="" docs="" tests="" cis="" others=""

while read -r hash subject; do
  [[ -z "$subject" ]] && continue
  type="chore" scope="" bang="" text="$subject"
  re='^([a-zA-Z]+)(\(([^)]+)\))?(!)?:[[:space:]]+(.+)$'
  if [[ "$subject" =~ $re ]]; then
    type="$(printf '%s' "${BASH_REMATCH[1]}" | tr '[:upper:]' '[:lower:]')"
    scope="${BASH_REMATCH[3]}"
    bang="${BASH_REMATCH[4]}"
    text="${BASH_REMATCH[5]}"
  fi
  if [[ -n "$scope" ]]; then
    entry="- **${scope}**: ${text} (\`${hash}\`)"
  else
    entry="- ${text} (\`${hash}\`)"
  fi
  key="others"
  if [[ -n "$bang" ]]; then
    key="breaking"
  else
    case "$type" in
      feat) key="feats" ;;
      fix|revert) key="fixes" ;;
      perf) key="perfs" ;;
      refactor) key="refactors" ;;
      docs) key="docs" ;;
      test) key="tests" ;;
      ci|build) key="cis" ;;
    esac
  fi
  case "$key" in
    breaking) breaking+="$entry"$'\n' ;;
    feats) feats+="$entry"$'\n' ;;
    fixes) fixes+="$entry"$'\n' ;;
    perfs) perfs+="$entry"$'\n' ;;
    refactors) refactors+="$entry"$'\n' ;;
    docs) docs+="$entry"$'\n' ;;
    tests) tests+="$entry"$'\n' ;;
    cis) cis+="$entry"$'\n' ;;
    others) others+="$entry"$'\n' ;;
  esac
done < <(git log --no-merges --format='%h %s' "$range")

section() {
  if [[ -n "$2" ]]; then
    printf '### %s\n\n%s\n' "$1" "$2"
  fi
}
section "不兼容变更" "$breaking"
section "新功能" "$feats"
section "修复" "$fixes"
section "性能" "$perfs"
section "重构" "$refactors"
section "文档" "$docs"
section "测试" "$tests"
section "构建与 CI" "$cis"
section "其他" "$others"

if [[ -n "${BENCHMARK_NOTES:-}" && -f "${BENCHMARK_NOTES}" && -s "${BENCHMARK_NOTES}" ]]; then
  echo
  cat "${BENCHMARK_NOTES}"
  echo
fi

if [[ -n "$prev" ]]; then
  echo "**完整变更**: https://github.com/${repo}/compare/${prev}...${tag}"
else
  echo "**完整变更**: https://github.com/${repo}/commits/${tag}"
fi
