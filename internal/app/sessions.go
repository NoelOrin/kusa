package app

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/NoelOrin/kusa/internal/mc/launch"
	"github.com/NoelOrin/kusa/internal/ui"
)

// cmdListSessions 返回运行中游戏会话的只读快照（按实例名排序）。
func (a *App) cmdListSessions() []ui.SessionView {
	a.mu.Lock()
	sessions := make(map[string]*launch.Session, len(a.sessions))
	for name, session := range a.sessions {
		sessions[name] = session
	}
	preparing := make(map[string]*launchPreparation, len(a.preparing))
	for name, prep := range a.preparing {
		preparing[name] = prep
	}
	a.mu.Unlock()
	views := make([]ui.SessionView, 0, len(sessions)+len(preparing))
	for name, prep := range preparing {
		if _, exists := sessions[name]; !exists {
			views = append(views, ui.SessionView{Instance: name, State: "starting", StartedAt: prep.startedAt.UnixMilli()})
		}
	}
	for name, session := range sessions {
		info := session.Info()
		views = append(views, ui.SessionView{
			Instance:  name,
			PID:       info.PID,
			State:     string(info.State),
			StartedAt: info.StartedAt.UnixMilli(),
		})
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Instance < views[j].Instance })
	return views
}

// sessionFor 返回指定实例的会话；不存在时报错。
func (a *App) sessionFor(instance string) (*launch.Session, error) {
	instance = strings.TrimSpace(instance)
	if instance == "" {
		return nil, fmt.Errorf("app: 实例名不能为空")
	}
	a.mu.Lock()
	session := a.sessions[instance]
	a.mu.Unlock()
	if session == nil {
		return nil, fmt.Errorf("app: 实例 %q 没有正在运行的游戏会话", instance)
	}
	return session, nil
}

func (a *App) cancelPreparing(instance string) bool {
	a.mu.Lock()
	prep := a.preparing[instance]
	a.mu.Unlock()
	if prep == nil {
		return false
	}
	prep.cancel()
	return true
}

// cmdCancelLaunch 结束指定实例的游戏会话进程或启动准备。
func (a *App) cmdCancelLaunch(ctx context.Context, instance string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("app: 结束游戏进程已取消: %w", err)
	}
	if a.cancelPreparing(instance) {
		return nil
	}
	session, err := a.sessionFor(instance)
	if err != nil {
		return err
	}
	return session.Cancel()
}

// cmdKillLaunch 强制结束指定实例的游戏会话进程。
func (a *App) cmdKillLaunch(ctx context.Context, instance string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("app: 强制结束游戏进程已取消: %w", err)
	}
	if a.cancelPreparing(instance) {
		return nil
	}
	session, err := a.sessionFor(instance)
	if err != nil {
		return err
	}
	return session.Kill()
}

// cmdExportStack 导出指定实例运行中游戏的 Java 线程栈到目标路径。
func (a *App) cmdExportStack(ctx context.Context, instance, dest string) error {
	if strings.TrimSpace(dest) == "" {
		return fmt.Errorf("app: 运行栈导出路径不能为空")
	}
	session, err := a.sessionFor(instance)
	if err != nil {
		return err
	}
	dumpCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	text, err := session.DumpStack(dumpCtx)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dest, []byte(text), 0o644); err != nil {
		return fmt.Errorf("app: 写入运行栈失败: %w", err)
	}
	return nil
}
