// Package app 是 kusa 的组装根。
//
// 只做一件事：把各域的构造按依赖顺序接起来，并把域能力装配成 ui.Commands。
// 业务逻辑不写在这里，这样每一层都能单独测试，接线出错也只可能出现在这个包。
package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/event"
	"github.com/NoelOrin/kusa/internal/log"
	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/mc/comp"
	"github.com/NoelOrin/kusa/internal/mc/install"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/mc/java"
	"github.com/NoelOrin/kusa/internal/mc/launch"
	"github.com/NoelOrin/kusa/internal/mc/link"
	"github.com/NoelOrin/kusa/internal/mc/loader"
	"github.com/NoelOrin/kusa/internal/mc/version"
	"github.com/NoelOrin/kusa/internal/net"
	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/store"
	"github.com/NoelOrin/kusa/internal/theme"
	"github.com/NoelOrin/kusa/internal/ui"
	"github.com/NoelOrin/kusa/internal/update"
)

// App 是一次运行所需的全部依赖。
type App struct {
	// Platform 是 OS 能力。
	Platform platform.OS
	// Config 是已校验的配置。
	Config config.Launcher
	// Version 是当前程序版本，用于更新比较与启动参数。
	Version string
	// Bus 是事件总线。
	Bus *event.Bus
	// Root 是游戏数据根目录（<DataDir>/game）。
	Root string
	// DataDir 是应用数据目录（platform.DataDir()，已含 kusa）。
	DataDir string
	// InstancesDir 是实例版本目录（<GameRoot>/versions），实例即版本目录。
	InstancesDir string
	// CacheDir 是缓存根目录（<DataDir>/cache）。
	CacheDir string
	// JavaDir 是托管 Java 安装根目录（<DataDir>/java）。
	JavaDir string
	// LogsDir 是日志目录（<DataDir>/logs）。
	LogsDir string
	// SecretsDir 是凭据目录（<DataDir>/secrets）。
	SecretsDir string
	// Store 是元数据存储；在 Start 中打开。
	Store *store.Store
	// Themes 是可用的自定义主题，按名索引。
	Themes map[string]theme.Theme
	// Theme 是当前主题管理器。
	Theme *theme.Manager
	// UI 是界面状态。
	UI *ui.State
	// netClient 是按当前代理/协议/DoH 配置构造的统一 HTTP 客户端。
	netClient *http.Client
	// compAPI 是资源项目 API 客户端，配置变更时更新其 HTTPClient。
	compAPI *comp.APIClient
	// Commands 是装配完成、注入 UI 的命令集合。
	Commands ui.Commands
	// Log 是应用日志器。
	Log *slog.Logger
	// logLevel 是运行时可热切换的日志级别。
	logLevel *slog.LevelVar
	// logWriter 是所有启动器日志的脱敏写入口。
	logWriter *log.ScrubWriter

	stdout  io.Writer
	logFile *log.File
	release func() error

	downloader *net.Downloader
	catalog    *version.Catalog
	loaders    *loader.Registry
	instances  *instance.Manager
	comp       *comp.Client
	auth       *auth.Manager
	servers    *serverStore
	tunnel     *link.ExternalTunnel
	checker    *update.Checker
	installer  *install.VersionInstaller
	tasks      *taskTracker

	mu      sync.Mutex
	started bool
	closed  bool
	// pendingUpdate 是最近一次检查发现且尚未应用的更新；受 mu 保护。
	pendingUpdate update.Info
	// applyingUpdate 表示更新正在应用，防止重复启动安装；受 mu 保护。
	applyingUpdate bool
	// instancesDirty 表示实例快照需要由 UI 线程重新拉取；受 mu 保护。
	instancesDirty bool
	baseCtx        context.Context
	cancel         context.CancelFunc
	unsubs         []func()
	updateWG       sync.WaitGroup
	sessionWG      sync.WaitGroup
	sessions       map[string]*launch.Session
	preparing      map[string]*launchPreparation
}

// New 组装一个 App。
//
// stdout 用于日志输出；测试里可传 bytes.Buffer。version 为空时不做版本比较
// （CLI 会传入 cli.Version）。主题加载失败不阻断启动：坏主题会记日志，回退默认主题。
func New(stdout io.Writer, version ...string) (*App, error) {
	v := ""
	if len(version) > 0 {
		v = version[0]
	}
	return newApp(platform.Current(), stdout, v)
}

// newApp 用指定平台实现构造 App，供测试注入临时数据目录。
func newApp(osImpl platform.OS, stdout io.Writer, version string) (*App, error) {
	dataDir, err := osImpl.DataDir()
	if err != nil {
		return nil, fmt.Errorf("app: 无法确定数据目录: %w", err)
	}

	cfg, err := config.Load(dataDir)
	if err != nil {
		return nil, err
	}
	root := filepath.Join(dataDir, "game")
	if v := strings.TrimSpace(cfg.Manage.GameRoot); v != "" {
		root = v
	}
	instancesDir := filepath.Join(root, "versions")
	cacheDir := filepath.Join(dataDir, "cache")
	logsDir := filepath.Join(dataDir, "logs")
	secretsDir := filepath.Join(dataDir, "secrets")
	javaDir := java.ManagedDir(dataDir)
	for _, dir := range []string{dataDir, root, instancesDir, cacheDir, javaDir, logsDir, secretsDir, filepath.Join(dataDir, theme.DirName)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("app: 创建目录 %s 失败: %w", dir, err)
		}
	}

	out := stdout
	if out == nil {
		out = io.Discard
	}
	level := log.LevelVar(levelFromLogConfig(cfg.Log))
	home, _ := os.UserHomeDir()
	logFile, ferr := log.OpenFile(logsDir, "launcher", log.MaxFileBytes)
	sink := out
	if ferr == nil {
		sink = io.MultiWriter(out, logFile)
	}
	logWriter := log.NewScrubWriter(sink, home)
	logger := log.New(logWriter, level)
	if ferr != nil {
		logger.Warn("无法打开日志文件", "dir", logsDir, log.KeyErr, ferr)
	}
	logger.Info("starting kusa", "platform", osImpl.Name(), "dataDir", dataDir, "debug", cfg.Log.Debug)

	if err := theme.RegisterUIFont(); err != nil {
		logger.Warn("内置界面字体注册失败，回退到系统字体", log.KeyErr, err)
	}

	themes, themeErr := theme.Loader{Dir: filepath.Join(dataDir, theme.DirName)}.Load()
	if themeErr != nil {
		// 坏文件不该让启动器打不开。
		logger.Warn("部分主题文件有问题", log.KeyErr, themeErr)
	}
	if themes == nil {
		themes = map[string]theme.Theme{}
	}
	// 内置主题始终可切换：中性默认与全部启动器色板（含默认暮紫）。
	builtins := append([]theme.Theme{theme.Default()}, theme.Presets()...)
	for _, preset := range builtins {
		if _, ok := themes[preset.Name]; !ok {
			themes[preset.Name] = preset
		}
	}

	spec, ok := themes[cfg.Theme.Name]
	if !ok {
		spec = theme.Launcher()
	}
	// 配置记录最近一次生效的主题：自定义主题以配置中的完整规格为准，
	// 内置主题以当前预设为底（含深色 token），保留用户选择的明暗模式与外观。
	if cfg.Theme.Name == spec.Name {
		if theme.IsBuiltinName(cfg.Theme.Name) {
			if cfg.Theme.Mode != "" {
				spec.Mode = cfg.Theme.Mode
			}
			spec.Appearance = cfg.Theme.Appearance
		} else {
			spec = cfg.Theme
		}
	}
	spec = spec.Normalize()
	cfg.Theme = spec
	themes[spec.Name] = spec

	manager, err := theme.NewManager(spec, dataDir)
	if err != nil {
		logger.Warn("主题不可用，回退到默认", log.KeyErr, err)
		manager, err = theme.NewManager(theme.Launcher(), dataDir)
		if err != nil {
			if logFile != nil {
				_ = logFile.Close()
			}
			return nil, err
		}
	}
	manager.SetFontFamily(cfg.UI.FontFamily)

	lang := effectiveLanguage(cfg)
	state := ui.NewState(lang)
	state.Region = effectiveRegion(cfg, lang)
	state.Version = version
	state.Theme = manager
	state.Themes = themes
	state.Settings = settingsViewFromConfig(cfg)

	a := &App{
		Platform:     osImpl,
		Config:       cfg,
		Version:      version,
		Bus:          event.NewBus(),
		Root:         root,
		DataDir:      dataDir,
		InstancesDir: instancesDir,
		CacheDir:     cacheDir,
		JavaDir:      javaDir,
		LogsDir:      logsDir,
		SecretsDir:   secretsDir,
		Themes:       themes,
		Theme:        manager,
		UI:           state,
		Log:          logger,
		logLevel:     level,
		logWriter:    logWriter,
		stdout:       out,
		logFile:      logFile,
		sessions:     map[string]*launch.Session{},
		preparing:    map[string]*launchPreparation{},
	}
	a.syncLogRetention(cfg.Log)
	return a, nil
}

// Run 启动窗口并进入事件循环。
//
// 调用前应先 Start 完成域装配与事件订阅；未 Start 时只启动界面。
func (a *App) Run() error {
	if err := a.Start(context.Background()); err != nil {
		return err
	}
	return a.UI.Run()
}
