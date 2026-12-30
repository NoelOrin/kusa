// Package java 探测与选择 Java 运行时。
//
// Minecraft 各版本对 Java 主版本有硬性要求（1.16- 用 8，1.17+ 用 16/17，
// 1.20.5+ 用 21）。选错版本游戏会直接崩在启动阶段，因此这里既解析
// 版本号，也提供按需求挑选的入口。
package java

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// ErrNotFound 表示没有满足要求的 Java。
var ErrNotFound = errors.New("java: 没有找到满足要求的运行时")

// ErrDownloadFailed 表示 Java 自动下载或解压安装失败。
var ErrDownloadFailed = errors.New("java: 自动下载 Java 失败")

// Runtime 是一个可用的 Java 运行时。
type Runtime struct {
	// Path 是 java 可执行文件路径。
	Path string
	// MajorVersion 是主版本号，如 8、17、21。
	MajorVersion int
	// Version 是完整版本串，如 "17.0.9"。
	Version string
	// Vendor 是发行商标识（能识别时）。
	Vendor string
	// Bits 是 Java 运行时位数（32 或 64）；无法从 -version 输出判断时为 0。
	Bits int
}

// versionPattern 抓取 java -version 输出里的版本号。
//
// 输出形如：
//
//	openjdk version "17.0.9" 2023-10-17
//	java version "1.8.0_392"
var versionPattern = regexp.MustCompile(`version "([^"]+)"`)

// vendorPattern 抓取发行商，如 OpenJDK、Oracle、Zulu、Temurin。
var vendorPattern = regexp.MustCompile(`(?i)(openjdk|oracle|zulu|temurin|adoptium|corretto|graalvm|microsoft|semeru)`)

// bitsPattern 抓取 -version 输出里的运行时位数，如 "64-Bit Server VM"。
var bitsPattern = regexp.MustCompile(`(?i)\b(32|64)-Bit\b`)

// Probe 执行 path -version 并解析结果。
func Probe(ctx context.Context, path string) (Runtime, error) {
	// java -version 把版本写到 stderr，这是 JDK 的既定行为。
	cmd := exec.CommandContext(ctx, path, "-version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return Runtime{}, fmt.Errorf("java: 执行 %s -version 失败: %w", path, err)
	}

	text := string(out)
	m := versionPattern.FindStringSubmatch(text)
	if m == nil {
		return Runtime{}, fmt.Errorf("java: 无法从 %s 的输出解析版本号: %q", path, firstLine(text))
	}

	version := m[1]
	major, err := ParseMajor(version)
	if err != nil {
		return Runtime{}, fmt.Errorf("java: 解析版本 %q 失败: %w", version, err)
	}

	rt := Runtime{Path: path, MajorVersion: major, Version: version}
	if v := vendorPattern.FindStringSubmatch(text); v != nil {
		rt.Vendor = strings.ToLower(v[1])
	}
	if v := bitsPattern.FindStringSubmatch(text); v != nil {
		rt.Bits, _ = strconv.Atoi(v[1])
	}
	return rt, nil
}

// ParseMajor 从版本串取主版本号，兼容旧式 "1.8.0_392"。
func ParseMajor(version string) (int, error) {
	parts := strings.Split(version, ".")
	if len(parts) == 0 {
		return 0, fmt.Errorf("版本串为空")
	}

	first, err := leadingInt(parts[0])
	if err != nil {
		return 0, err
	}
	// 1.x 时代的写法：主版本在第二段。
	if first == 1 && len(parts) > 1 {
		second, err := leadingInt(parts[1])
		if err != nil {
			return 0, err
		}
		return second, nil
	}
	return first, nil
}

// leadingInt 取字符串开头的数字，忽略 "8u392" 这类后缀。
func leadingInt(s string) (int, error) {
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, fmt.Errorf("%q 不以数字开头", s)
	}
	return strconv.Atoi(s[:end])
}

// Select 从候选里挑出满足所需主版本的那个。
//
// 优先精确匹配；没有精确匹配时取最低的满足版本，避免用 21 去跑需要 17 的版本。
func Select(candidates []Runtime, required int) (Runtime, error) {
	var best *Runtime
	for i := range candidates {
		c := candidates[i]
		if c.MajorVersion < required {
			continue
		}
		if best == nil || c.MajorVersion < best.MajorVersion {
			best = &candidates[i]
		}
	}
	if best == nil {
		return Runtime{}, fmt.Errorf("%w：需要 Java %d 及以上，候选 %d 个均不满足", ErrNotFound, required, len(candidates))
	}
	return *best, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
