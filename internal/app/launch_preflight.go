package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/mc/install"
	"github.com/NoelOrin/kusa/internal/mc/launch"
	"github.com/NoelOrin/kusa/internal/mc/version"
)

// launchPreparation 记录一个尚未拉起游戏进程的启动准备任务，供列表展示与取消。
type launchPreparation struct {
	cancel    context.CancelFunc
	startedAt time.Time
}

// beginLaunchPreparation 占用实例的启动准备位并派生可取消的准备上下文。
func (a *App) beginLaunchPreparation(name string) (context.Context, context.CancelFunc, func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.preparing == nil {
		a.preparing = map[string]*launchPreparation{}
	}
	if _, ok := a.preparing[name]; ok {
		return nil, nil, nil, fmt.Errorf("app: %w", launch.ErrSessionRunning)
	}
	if existing := a.sessions[name]; existing != nil {
		if st := existing.State(); st == launch.StateStarting || st == launch.StateRunning {
			return nil, nil, nil, fmt.Errorf("app: %w", launch.ErrSessionRunning)
		}
	}
	sessionCtx, cancel := context.WithCancel(a.baseCtx)
	prep := &launchPreparation{cancel: cancel, startedAt: time.Now()}
	a.preparing[name] = prep
	var once sync.Once
	finish := func() {
		once.Do(func() {
			a.mu.Lock()
			if a.preparing[name] == prep {
				delete(a.preparing, name)
			}
			a.mu.Unlock()
		})
	}
	return sessionCtx, cancel, finish, nil
}

func (a *App) publishLaunchStage(name, stage string) {
	if a.Bus != nil {
		a.Bus.Publish(event.TopicLaunchStage, event.LaunchStage{Instance: name, Stage: stage})
	}
}

// ensureLaunchFiles 在启动前补齐缺失的客户端 jar、库、资源与 natives，并落盘合并清单避免重复解析。
func (a *App) ensureLaunchFiles(ctx context.Context, m version.Manifest, instanceName string) error {
	if a.downloader == nil {
		return nil
	}
	cfg := a.configSnapshot()
	buildOpts := install.BuildOptions{PreferMojang: cfg.PreferMojang, Mirrors: cfg.DownloadMirrors}
	if a.catalog != nil && m.AssetIndex != nil && m.AssetIndex.ID != "" {
		index, err := a.catalog.AssetIndex(ctx, m)
		if err != nil {
			return fmt.Errorf("app: 获取资源索引失败: %w", err)
		}
		buildOpts.AssetIndex = index
	}
	plan, err := install.BuildWithOptions(m, install.Layout{Root: a.Root, VersionID: instanceName}, install.CurrentEnvironment(), buildOpts)
	if err != nil {
		return fmt.Errorf("app: 规划启动文件检查失败: %w", err)
	}
	report := func(p install.Progress) {
		if a.Bus != nil {
			a.Bus.Publish(event.TopicInstallProgress, event.InstallProgress{VersionID: instanceName, Step: string(install.StageDownload), Done: p.Done, Total: p.Total})
		}
	}
	if err := install.Execute(ctx, plan, a.downloader, report); err != nil {
		return fmt.Errorf("app: 启动前补齐版本文件失败: %w", err)
	}
	disk := m
	disk.ID = instanceName
	disk.InheritsFrom = ""
	if err := install.WriteVersionManifest(a.Root, instanceName, disk); err != nil {
		return err
	}
	return nil
}
