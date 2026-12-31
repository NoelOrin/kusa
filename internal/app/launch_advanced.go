package app

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/platform"
)

// launchAdvanced 是全局与实例合并后的启动高级设置。
type launchAdvanced struct {
	MemoryInitialMB  int
	LockMemory       bool
	CustomInfo       string
	PreLaunchCommand string
	PreLaunchWait    bool
	ProcessPriority  string
	IPStack          string
	WindowTitle      string
}

// effectiveLaunchAdvanced 合并全局默认与实例覆盖（实例非零/非空优先）。
func (a *App) effectiveLaunchAdvanced(cfg config.Launcher, inst instance.Instance) launchAdvanced {
	adv := launchAdvanced{
		MemoryInitialMB:  cfg.Launch.MemoryInitialMB,
		LockMemory:       cfg.Launch.LockMemory,
		CustomInfo:       strings.TrimSpace(cfg.Launch.CustomInfo),
		PreLaunchCommand: strings.TrimSpace(cfg.Launch.PreLaunchCommand),
		PreLaunchWait:    cfg.Launch.PreLaunchWait,
		ProcessPriority:  cfg.Launch.EffectiveProcessPriority(),
		IPStack:          cfg.Launch.EffectiveIPStack(),
		WindowTitle:      strings.TrimSpace(cfg.Launch.WindowTitle),
	}
	if inst.MemoryInitialMB > 0 {
		adv.MemoryInitialMB = inst.MemoryInitialMB
	}
	if inst.LockMemory != nil {
		adv.LockMemory = *inst.LockMemory
	}
	if v := strings.TrimSpace(inst.CustomInfo); v != "" {
		adv.CustomInfo = v
	}
	if v := strings.TrimSpace(inst.PreLaunchCommand); v != "" {
		adv.PreLaunchCommand = v
	}
	if inst.PreLaunchWait != nil {
		adv.PreLaunchWait = *inst.PreLaunchWait
	}
	if v := strings.TrimSpace(inst.ProcessPriority); v != "" {
		adv.ProcessPriority = v
	}
	if v := strings.TrimSpace(inst.IPStack); v != "" {
		adv.IPStack = v
	}
	if v := strings.TrimSpace(inst.WindowTitle); v != "" {
		adv.WindowTitle = v
	}
	return adv
}

// runPreLaunchCommand 在启动游戏前执行启动前命令。
//
// wait 为 true 时等待命令完成，非零退出即中止启动；为 false 时后台启动、不等待结果。
func (a *App) runPreLaunchCommand(ctx context.Context, command string, wait bool) error {
	command = strings.TrimSpace(command)
	if command == "" {
		return nil
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/c", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	if wait {
		out, err := cmd.CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg != "" {
				return fmt.Errorf("app: 启动前命令失败: %w: %s", err, msg)
			}
			return fmt.Errorf("app: 启动前命令失败: %w", err)
		}
		return nil
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("app: 启动前命令失败: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// windowTitleFor 展开窗口标题模板中的 {name}/{user}/{login} 占位符。
func windowTitleFor(template, instanceName, user, login string) string {
	template = strings.TrimSpace(template)
	if template == "" {
		return ""
	}
	r := strings.NewReplacer("{name}", instanceName, "{user}", user, "{login}", login)
	return r.Replace(template)
}

// applyProcessPriority 在平台支持时设置游戏进程优先级；失败只记录日志，不阻断游戏。
func (a *App) applyProcessPriority(pid int, level string) {
	if pid <= 0 || level == "" || level == "normal" {
		return
	}
	p, ok := a.Platform.(platform.ProcessPrioritizer)
	if !ok {
		a.Log.Warn("当前平台不支持设置进程优先级", "level", level)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := p.SetProcessPriority(ctx, pid, level); err != nil {
		a.Log.Warn("设置游戏进程优先级失败", "pid", pid, "level", level, log.KeyErr, err)
	}
}

// applyWindowTitle 在平台支持时反复尝试重命名游戏窗口（等待窗口创建），失败只记录日志。
func (a *App) applyWindowTitle(ctx context.Context, pid int, title string) {
	if pid <= 0 || strings.TrimSpace(title) == "" {
		return
	}
	w, ok := a.Platform.(platform.WindowTitler)
	if !ok {
		a.Log.Warn("当前平台不支持重命名游戏窗口")
		return
	}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	var lastErr error
	for i := 0; i < 60; i++ {
		if ctx.Err() != nil {
			return
		}
		if err := w.RenameWindow(ctx, pid, title); err == nil {
			return
		} else {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
	if lastErr != nil {
		a.Log.Warn("重命名游戏窗口失败", "pid", pid, log.KeyErr, lastErr)
	}
}
