package platform

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// envEntry 匹配一个环境变量赋值的起始。
var envEntry = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*=.+")

// parseProcessEnvironment 从 ps eww 输出中解析 KEY=VALUE 环境变量。
func parseProcessEnvironment(text string) []string {
	var env []string
	started := false
	for _, token := range strings.Fields(text) {
		if !started {
			if envEntry.MatchString(token) {
				started = true
			} else {
				continue
			}
		}
		env = append(env, token)
	}
	return env
}

// darwinEnvironment 用 ps 读取目标进程的环境变量。
func darwinEnvironment(ctx context.Context, pid int) ([]string, error) {
	if err := guardOS("darwin"); err != nil {
		return nil, err
	}
	out, err := runCommandOutput(ctx, 5*time.Second, "ps", "eww", "-p", strconv.Itoa(pid), "-o", "command=")
	if err != nil {
		return nil, err
	}
	return parseProcessEnvironment(out), nil
}

// shQuote 将参数转成 shell 单引号字面量。
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// winArgQuote 按批处理规则引用含空格或引号的参数。
func winArgQuote(s string) string {
	if s == "" || (!strings.ContainsAny(s, " \t\"&|^<>") && !strings.HasSuffix(s, "\\")) {
		return s
	}
	return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
}

// launchScriptFor 生成平台原生启动脚本文本。
func launchScriptFor(goos string, spec ScriptSpec) (string, error) {
	if err := guardOS(goos); err != nil {
		return "", err
	}
	if spec.Target == "" {
		return "", fmt.Errorf("platform: 启动脚本缺少目标程序")
	}
	dir := spec.WorkingDir
	args := make([]string, 0, len(spec.Args))
	switch goos {
	case "windows":
		if dir == "" {
			dir = "%~dp0"
		}
		for _, arg := range spec.Args {
			args = append(args, winArgQuote(arg))
		}
		line := winArgQuote(spec.Target)
		if len(args) > 0 {
			line += " " + strings.Join(args, " ")
		}
		return "@echo off\r\ncd /D " + winArgQuote(dir) + "\r\n" + line + "\r\n", nil
	case "darwin":
		if dir != "" {
			dir = "cd " + shQuote(dir) + "\n"
		}
		args = append(args, spec.Target)
		for _, arg := range spec.Args {
			args = append(args, shQuote(arg))
		}
		return "#!/bin/sh\n" + dir + "exec " + strings.Join(args, " ") + "\n", nil
	default:
		return "", ErrUnsupported
	}
}

// cleanupProcess 终止同名残留进程；不存在匹配进程时不报错。
func cleanupProcess(ctx context.Context, goos, name string) error {
	if err := guardOS(goos); err != nil {
		return err
	}
	if name == "" {
		return fmt.Errorf("platform: 清理进程缺少名称")
	}
	var tool string
	var args []string
	switch goos {
	case "windows":
		tool, args = "taskkill", []string{"/F", "/T", "/IM", name}
	case "darwin":
		tool, args = "pkill", []string{"-x", name}
	default:
		return ErrUnsupported
	}
	_, err := runCommandOutput(ctx, 10*time.Second, tool, args...)
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "not found") || strings.Contains(msg, "no such process") ||
			strings.Contains(msg, "exit status 1") {
			return nil
		}
		return err
	}
	return nil
}
