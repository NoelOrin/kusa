#!/usr/bin/env python3
"""解析 Go benchmark 输出，与同一分支最近三次记录对比并生成 Markdown 报告。

子命令:
  report  对比本次结果与前三次历史记录，生成 result JSON 与 Markdown 报告；超过阈值时退出码为 1
  append  把本次 result JSON 追加到历史文件（供 CI 在基准通过后写回 benchmark-data 分支）
"""

from __future__ import annotations

import argparse
import json
import os
import re
import statistics
import sys
from datetime import datetime, timezone
from pathlib import Path

# go test -benchmem 的行可能带额外自定义指标（如 MB/s、views/op），按名称分别提取。
BENCH_LINE = re.compile(r"^(Benchmark\S+)\s+\d+\s+([0-9.]+)\s+ns/op(?:\s|$)")
BENCH_BYTES = re.compile(r"\s([0-9.]+)\s+B/op(?:\s|$)")
BENCH_ALLOCS = re.compile(r"\s([0-9.]+)\s+allocs/op(?:\s|$)")
SUFFIX_RE = re.compile(r"-\d+$")
METRICS = (
    ("ns_op", "ns/op", "time"),
    ("bytes_op", "B/op", "memory"),
    ("allocs_op", "allocs/op", "memory"),
)
HISTORY_VERSION = 1


def parse_raw(text: str) -> tuple[dict[str, dict[str, list[float]]], dict[str, str]]:
    samples: dict[str, dict[str, list[float]]] = {}
    env: dict[str, str] = {}
    for line in text.splitlines():
        for key in ("goos", "goarch", "cpu"):
            prefix = f"{key}: "
            if line.startswith(prefix):
                env[key] = line[len(prefix) :].strip()
        stripped = line.strip()
        match = BENCH_LINE.match(stripped)
        if not match:
            continue
        bytes_match = BENCH_BYTES.search(stripped)
        allocs_match = BENCH_ALLOCS.search(stripped)
        if not bytes_match or not allocs_match:
            continue
        name = SUFFIX_RE.sub("", match.group(1))
        bucket = samples.setdefault(name, {"ns": [], "bytes": [], "allocs": []})
        bucket["ns"].append(float(match.group(2)))
        bucket["bytes"].append(float(bytes_match.group(1)))
        bucket["allocs"].append(float(allocs_match.group(1)))
    return samples, env


def summarize(samples: dict[str, dict[str, list[float]]]) -> dict[str, dict[str, float]]:
    summary: dict[str, dict[str, float]] = {}
    for name in sorted(samples):
        bucket = samples[name]
        summary[name] = {
            "ns_op": round(statistics.median(bucket["ns"]), 2),
            "bytes_op": round(statistics.median(bucket["bytes"]), 2),
            "allocs_op": round(statistics.median(bucket["allocs"]), 2),
        }
    return summary


def load_history(path: str) -> dict:
    file = Path(path)
    if not file.is_file():
        return {"version": HISTORY_VERSION, "branches": {}}
    try:
        data = json.loads(file.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return {"version": HISTORY_VERSION, "branches": {}}
    if not isinstance(data, dict) or not isinstance(data.get("branches"), dict):
        return {"version": HISTORY_VERSION, "branches": {}}
    return data


def reference_records(history: dict, branch: str, count: int) -> list[dict]:
    records = history.get("branches", {}).get(branch, [])
    if not isinstance(records, list):
        return []
    return [r for r in records if isinstance(r, dict)][-count:]


def baseline_value(refs: list[dict], name: str, metric: str) -> float | None:
    values = []
    for record in refs:
        bench = record.get("benchmarks", {}).get(name, {})
        value = bench.get(metric)
        if isinstance(value, (int, float)):
            values.append(float(value))
    return statistics.median(values) if values else None


def fmt_value(value: float | None, metric: str) -> str:
    if value is None:
        return "—"
    if metric in ("bytes_op", "allocs_op"):
        if abs(value - round(value)) < 0.05:
            return f"{round(value):,}"
        return f"{value:,.1f}"
    if abs(value) >= 1000:
        return f"{value:,.0f}"
    if abs(value) >= 100:
        return f"{value:.1f}"
    return f"{value:.2f}"


def fmt_pct(ratio: float) -> str:
    return f"{ratio * 100:+.1f}%"


def evaluate(cur: float, base: float | None, threshold: float) -> tuple[bool, str]:
    if base is None:
        return False, "—"
    if base == 0:
        if cur > 0:
            return True, "新增"
        return False, "0.0%"
    ratio = (cur - base) / base
    regressed = cur > base * (1 + threshold)
    return regressed, fmt_pct(ratio)


def build_markdown(
    branch: str,
    refs: list[dict],
    summary: dict[str, dict[str, float]],
    env: dict[str, str],
    count: int,
    time_threshold: float,
    mem_threshold: float,
    regressions: list[str],
    missing_baselines: list[str],
) -> str:
    lines: list[str] = ["### 性能基准", ""]
    platform = "/".join(x for x in (env.get("goos", ""), env.get("goarch", "")) if x) or "未知平台"
    cpu = env.get("cpu", "")
    env_bits = [f"`{platform}`"]
    if cpu:
        env_bits.append(cpu)
    env_bits.append(f"样本 {count} 次取中位数")
    if refs:
        env_bits.append(f"参考：`{branch}` 前 {len(refs)} 次记录")
    else:
        env_bits.append("参考：无（首次记录）")
    lines.append(" · ".join(env_bits))
    lines.append("")
    lines.append(
        f"阈值：耗时 +{time_threshold * 100:.0f}% / 内存分配 +{mem_threshold * 100:.0f}%（超过即阻断）"
    )
    lines.append("")
    lines.append("| 基准 | ns/op | 偏差 | B/op | 偏差 | allocs/op | 偏差 |")
    lines.append("| --- | ---: | ---: | ---: | ---: | ---: | ---: |")
    for name in sorted(summary):
        values = summary[name]
        cells = [f"`{name}`"]
        for metric, _, kind in METRICS:
            cur = values[metric]
            base = baseline_value(refs, name, metric)
            threshold = time_threshold if kind == "time" else mem_threshold
            regressed, delta = evaluate(cur, base, threshold)
            if regressed:
                delta = f"**{delta}** ❌"
            cells.append(fmt_value(cur, metric))
            cells.append(delta)
        lines.append("| " + " | ".join(cells) + " |")
    lines.append("")
    if regressions:
        lines.append("**❌ 检测到性能回退，已阻断：**")
        lines.append("")
        lines.extend(f"- {item}" for item in regressions)
        lines.append("")
    else:
        lines.append("未发现超过阈值的性能回退。")
        lines.append("")
    if missing_baselines:
        label = "暂无参考数据（首次记录）：" if not refs else "暂无参考数据（新增基准）："
        lines.append(label + "、".join(f"`{n}`" for n in sorted(missing_baselines)))
        lines.append("")
    return "\n".join(lines)


def cmd_report(args: argparse.Namespace) -> int:
    raw_text = Path(args.raw).read_text(encoding="utf-8")
    samples, env = parse_raw(raw_text)
    if not samples:
        print("未从 benchmark 输出中解析到任何结果", file=sys.stderr)
        return 1
    summary = summarize(samples)
    history = load_history(args.history)
    refs = reference_records(history, args.branch, args.reference_count)

    regressions: list[str] = []
    missing_baselines: list[str] = []
    for name in sorted(summary):
        has_baseline = False
        for metric, label, kind in METRICS:
            cur = summary[name][metric]
            base = baseline_value(refs, name, metric)
            if base is None:
                continue
            has_baseline = True
            threshold = args.time_threshold if kind == "time" else args.mem_threshold
            regressed, delta = evaluate(cur, base, threshold)
            if regressed:
                expected = base * (1 + threshold) if base > 0 else 0
                regressions.append(
                    f"`{name}` {label}：当前 {fmt_value(cur, metric)}，参考 {fmt_value(base, metric)}，"
                    f"偏差 {delta}，阈值 +{threshold * 100:.0f}%（允许上限 {fmt_value(expected, metric)}）"
                )
        if refs and not has_baseline:
            missing_baselines.append(name)

    record = {
        "version": 1,
        "branch": args.branch,
        "commit": args.commit,
        "run_id": str(args.run_id),
        "recorded_at": datetime.now(timezone.utc).replace(microsecond=0).isoformat().replace("+00:00", "Z"),
        "environment": env,
        "samples": args.count,
        "thresholds": {"time": args.time_threshold, "memory": args.mem_threshold},
        "benchmarks": summary,
    }

    markdown = build_markdown(
        args.branch,
        refs,
        summary,
        env,
        args.count,
        args.time_threshold,
        args.mem_threshold,
        regressions,
        missing_baselines,
    )
    Path(args.result).write_text(json.dumps(record, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    Path(args.markdown).write_text(markdown + "\n", encoding="utf-8")
    print(markdown)

    if regressions:
        print("\n性能回退：", file=sys.stderr)
        for item in regressions:
            print(f"- {item}", file=sys.stderr)
        return 1
    return 0


def cmd_append(args: argparse.Namespace) -> int:
    history = load_history(args.history)
    record = json.loads(Path(args.result).read_text(encoding="utf-8"))
    branch = record.get("branch", "")
    if not branch:
        print("result 缺少 branch 字段", file=sys.stderr)
        return 1
    records = history.setdefault("branches", {}).get(branch, [])
    if not isinstance(records, list):
        records = []
    records.append(record)
    if args.keep > 0:
        records = records[-args.keep :]
    history["version"] = HISTORY_VERSION
    history["branches"][branch] = records
    tmp = f"{args.history}.tmp"
    Path(tmp).write_text(json.dumps(history, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    os.replace(tmp, args.history)
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="command", required=True)

    report = sub.add_parser("report", help="对比前三次记录并生成报告")
    report.add_argument("--raw", required=True, help="go test -bench 的原始输出文件")
    report.add_argument("--history", required=True, help="历史记录 JSON（不存在时按空历史处理）")
    report.add_argument("--branch", required=True, help="参考与记录所属分支")
    report.add_argument("--commit", default="", help="当前提交 SHA")
    report.add_argument("--run-id", default="", help="CI 运行 ID")
    report.add_argument("--count", type=int, default=5, help="每个基准的样本数")
    report.add_argument("--result", required=True, help="输出的本次结果 JSON")
    report.add_argument("--markdown", required=True, help="输出的 Markdown 报告")
    report.add_argument("--reference-count", type=int, default=3, help="参考的历史记录条数")
    report.add_argument("--time-threshold", type=float, default=0.30, help="ns/op 回退阻断阈值")
    report.add_argument("--mem-threshold", type=float, default=0.10, help="B/op 与 allocs/op 回退阻断阈值")
    report.set_defaults(func=cmd_report)

    append = sub.add_parser("append", help="把本次结果追加进历史文件")
    append.add_argument("--history", required=True, help="历史记录 JSON")
    append.add_argument("--result", required=True, help="本次结果 JSON")
    append.add_argument("--keep", type=int, default=30, help="每个分支最多保留的历史条数")
    append.set_defaults(func=cmd_append)

    args = parser.parse_args()
    return args.func(args)


if __name__ == "__main__":
    raise SystemExit(main())
