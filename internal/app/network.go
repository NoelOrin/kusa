package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/mc/auth"
	"github.com/NoelOrin/kusa/internal/mc/instance"
	"github.com/NoelOrin/kusa/internal/mc/java"
	"github.com/NoelOrin/kusa/internal/net/transport"
	"github.com/NoelOrin/kusa/internal/store"
)

// proxyPassword 从 secrets/ 读取已保存的代理密码；未设置时返回空串。
func (a *App) proxyPassword() string {
	if a.SecretsDir == "" || a.Platform == nil {
		return ""
	}
	data, err := store.GetSecret(context.Background(), a.SecretsDir, a.Platform, "proxy.password")
	if err != nil {
		return ""
	}
	return string(data)
}

// networkClient 按配置构造统一 HTTP 客户端（代理、HTTP 协议偏好、DoH）。
func (a *App) networkClient(cfg config.Launcher) (*http.Client, error) {
	return transport.NewClient(transport.Options{
		ProxyMode:     cfg.Network.ProxyMode,
		ProxyURL:      cfg.Network.ProxyURL,
		ProxyUsername: cfg.Network.ProxyUsername,
		ProxyPassword: a.proxyPassword(),
		HTTPProtocol:  cfg.Manage.HTTPProtocol,
		DoH:           cfg.Network.DoH,
	})
}

// applyNetworkClients 把新配置对应 HTTP 客户端应用到下载器、API、认证与 Java 下载。
func (a *App) applyNetworkClients(cfg config.Launcher) error {
	client, err := a.networkClient(cfg)
	if err != nil {
		return err
	}
	a.netClient = client
	if a.downloader != nil {
		a.downloader.Client = client
	}
	if a.compAPI != nil {
		a.compAPI.HTTPClient = client
	}
	if a.auth != nil {
		if ms, ok := a.auth.Providers[auth.MethodMicrosoft].(*auth.MicrosoftProvider); ok {
			ms.Client = client
			ms.ClientID = cfg.MicrosoftClientID
			ms.RedirectURI = cfg.MicrosoftRedirectURI
		}
		if yg, ok := a.auth.Providers[auth.MethodYggdrasil].(*auth.YggdrasilProvider); ok {
			yg.Client = client
		}
	}
	java.SetHTTPClient(client)
	if a.UI != nil {
		a.UI.Settings.ProxyHasPassword = a.proxyPassword() != ""
	}
	return nil
}

// gameRootFor 返回配置决定的游戏根目录。
func (a *App) gameRootFor(cfg config.Launcher) string {
	if v := strings.TrimSpace(cfg.Manage.GameRoot); v != "" {
		return v
	}
	return filepath.Join(a.DataDir, "game")
}

// applyGameRoot 在游戏目录变更后重建依赖根目录的域对象并刷新实例快照。
func (a *App) applyGameRoot(cfg config.Launcher) {
	root := a.gameRootFor(cfg)
	if root == a.Root {
		return
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		a.Log.Warn("创建新的游戏目录失败，保留原目录", "path", root, "err", err)
		return
	}
	a.Root = root
	a.instances = instance.NewManager(a.InstancesDir, a.Root)
	if a.installer != nil {
		a.installer.root = a.Root
	}
	if a.UI != nil {
		a.refreshInstances(context.Background())
	}
}

// versionSourceFor 返回版本列表使用的下载源；未设置时沿用文件下载源。
func versionSourceFor(cfg config.Launcher) string {
	if v := strings.TrimSpace(cfg.Manage.VersionSource); v != "" {
		return v
	}
	return cfg.DownloadSource
}
