// Package cli 承载 kusa 的命令行入口。
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/NoelOrin/kusa/internal/app"
	"github.com/NoelOrin/kusa/internal/app/update"
	"github.com/NoelOrin/kusa/internal/config"
)

// Version 是 kusa 的版本串；发布构建通过 -ldflags -X 注入 tag 版本。
var Version = "0.1.0"

// Run 执行一次命令并返回进程退出码。
//
// 无参数时启动图形界面；带参数时处理 info/version/help 与
// modpack/update/config 等无窗口命令。
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "version", "--version", "-v":
			fmt.Fprintf(stdout, "kusa %s\n", Version)
			return 0
		case "info":
			return runInfo(stdout, stderr)
		case "help", "--help", "-h":
			printHelp(stdout)
			return 0
		case "modpack":
			return runModpack(args[1:], stdout, stderr)
		case "update":
			return runUpdate(args[1:], stdout, stderr)
		case "config":
			return runConfig(args[1:], stdout, stderr)
		default:
			fmt.Fprintf(stderr, "未知命令：%s\n", args[0])
			return 2
		}
	}
	return runGUI(stderr)
}

// printHelp 打印命令用法。
func printHelp(w io.Writer) {
	fmt.Fprintln(w, "用法：kusa [version|info|help|modpack|update|config]（无参数启动界面）")
	fmt.Fprintln(w, "  modpack import <文件>  导入整合包")
	fmt.Fprintln(w, "  update check           检查更新")
	fmt.Fprintln(w, "  config show            显示当前配置")
	fmt.Fprintln(w, "  config reset           恢复默认配置")
}

// runGUI 启动图形界面：先完成 Start（单实例、各域装配、事件订阅），再进入窗口事件循环。
func runGUI(stderr io.Writer) int {
	a, err := app.New(stderr, Version)
	if err != nil {
		fmt.Fprintf(stderr, "启动失败：%v\n", err)
		return 1
	}
	if err := a.Start(context.Background()); err != nil {
		fmt.Fprintf(stderr, "启动失败：%v\n", err)
		_ = a.Close()
		return 1
	}
	defer func() { _ = a.Close() }()
	if err := a.Run(); err != nil {
		fmt.Fprintf(stderr, "运行失败：%v\n", err)
		return 1
	}
	return 0
}

// runInfo 打印运行时环境，供排查问题用。
func runInfo(stdout, stderr io.Writer) int {
	a, err := app.New(stderr, Version)
	if err != nil {
		fmt.Fprintf(stderr, "读取环境失败：%v\n", err)
		return 1
	}
	defer func() { _ = a.Close() }()

	fmt.Fprintf(stdout, "版本：%s\n", Version)
	fmt.Fprintf(stdout, "平台：%s\n", a.Platform.Name())
	fmt.Fprintf(stdout, "游戏目录：%s\n", a.Root)
	fmt.Fprintf(stdout, "语言：%s\n", a.Config.Language)
	fmt.Fprintf(stdout, "下载来源：%s\n", a.Config.DownloadSource)
	return 0
}

// withApp 构造并启动 App，执行 fn 后关闭；用于无窗口子命令。
func withApp(stderr io.Writer, fn func(ctx context.Context, a *app.App) error) int {
	a, err := app.New(stderr, Version)
	if err != nil {
		fmt.Fprintf(stderr, "启动失败：%v\n", err)
		return 1
	}
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		fmt.Fprintf(stderr, "启动失败：%v\n", err)
		_ = a.Close()
		return 1
	}
	defer func() { _ = a.Close() }()
	if err := fn(ctx, a); err != nil {
		fmt.Fprintf(stderr, "失败：%v\n", err)
		return 1
	}
	return 0
}

// runModpack 处理 modpack 子命令。
func runModpack(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "import" {
		fmt.Fprintln(stderr, "用法：kusa modpack import <文件>")
		return 2
	}
	if len(args) < 2 || args[1] == "" {
		fmt.Fprintln(stderr, "用法：kusa modpack import <文件>")
		return 2
	}
	path := args[1]
	return withApp(stderr, func(ctx context.Context, a *app.App) error {
		if err := a.Commands.ImportModpack(ctx, path); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "已导入整合包：%s\n", path)
		return nil
	})
}

// runUpdate 处理 update 子命令。
func runUpdate(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "check" {
		fmt.Fprintln(stderr, "用法：kusa update check")
		return 2
	}
	return withApp(stderr, func(ctx context.Context, a *app.App) error {
		info, err := a.CheckUpdate(ctx)
		if errors.Is(err, update.ErrNotConfigured) {
			fmt.Fprintln(stdout, "未配置更新源")
			return nil
		}
		if err != nil {
			return err
		}
		if info.Version == "" {
			fmt.Fprintln(stdout, "已是最新版本")
			return nil
		}
		fmt.Fprintf(stdout, "发现新版本：%s\n", info.Version)
		if info.Notes != "" {
			fmt.Fprintf(stdout, "更新说明：%s\n", info.Notes)
		}
		fmt.Fprintf(stdout, "下载地址：%s\n", info.URL)
		return nil
	})
}

// runConfig 处理 config 子命令。
func runConfig(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "用法：kusa config show|reset")
		return 2
	}
	switch args[0] {
	case "show":
		a, err := app.New(stderr, Version)
		if err != nil {
			fmt.Fprintf(stderr, "读取配置失败：%v\n", err)
			return 1
		}
		defer func() { _ = a.Close() }()
		data, err := json.MarshalIndent(a.Config, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "编码配置失败：%v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "配置文件：%s\n%s\n", filepath.Join(a.DataDir, config.FileName), data)
		return 0
	case "reset":
		if err := app.ResetConfig(); err != nil {
			fmt.Fprintf(stderr, "恢复默认配置失败：%v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, "已恢复默认配置")
		return 0
	default:
		fmt.Fprintln(stderr, "用法：kusa config show|reset")
		return 2
	}
}
