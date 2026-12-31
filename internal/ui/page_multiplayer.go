package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// ServerDraft 是联机页的添加/编辑服务器草稿。
type ServerDraft struct {
	// Name 是服务器显示名。
	Name string
	// Addr 是服务器地址。
	Addr string
}

// viewMultiplayer 绘制联机大厅：EasyTier 组网、房间开发中提示与服务器列表。
func (s *State) viewMultiplayer(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	s.autoPingServers()
	uiCard(c, s.tr(i18n.ToolsLobbyTitle), func() {
		s.tunnelControls(c)
		uiDivider(c)
		s.roomControls(c)
	})

	uiCard(c, s.tr(i18n.ToolsServers), func() {
		if len(s.Servers) == 0 {
			uiHint(c, s.tr(i18n.ToolsNoServers))
		}
		for _, srv := range s.Servers {
			srv := srv
			if s.ServerEditID == srv.ID {
				s.serverEditRow(c)
				continue
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Icon(c, lucide.Server()).FontSize(16).TextColor(tk.TextTertiary).Shrink(0)
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, srv.Name).FontSize(14).TextColor(tk.Text).SingleLine()
						ui.Text(c, srv.Addr).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
					})
					desc := srv.MOTD
					if srv.Err != "" {
						desc = srv.Err
					} else if srv.Online > 0 || srv.Max > 0 {
						info := fmt.Sprintf("%d/%d · %d %s", srv.Online, srv.Max, srv.LatencyMS, s.tr(i18n.ToolsLatencyUnit))
						if desc != "" {
							desc += " · " + info
						} else {
							desc = info
						}
					}
					if desc != "" {
						color := tk.TextTertiary
						if srv.Err != "" {
							color = tk.Error
						}
						ui.Text(c, desc).FontSize(12).TextColor(color).SingleLine()
					}
				})
				ping := uiButtonSecondary(c, s.tr(i18n.ActionPing))
				if ping.Clicked() {
					s.pingServer(srv.ID, srv.Addr)
				}
				copyBtn := uiButtonSecondary(c, s.tr(i18n.ToolsServerCopyAddr))
				if copyBtn.Clicked() {
					s.copyServerAddr(srv.Addr)
				}
				editBtn := uiButtonSecondary(c, s.tr(i18n.ToolsServerEdit))
				if editBtn.Clicked() {
					s.ServerEditID = srv.ID
					s.ServerEditDraft = ServerDraft{Name: srv.Name, Addr: srv.Addr}
				}
				deleteBtn := uiButtonSecondary(c, s.tr(i18n.ToolsServerDelete))
				if deleteBtn.Clicked() {
					s.deleteServer(srv.ID)
				}
			})
		}
		uiDivider(c)
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.ToolsServerName))
				field.Input(c, &s.ServerDraft.Name, field.InputProps{Variant: field.InputFilled,
					Placeholder: s.tr(i18n.ToolsServerNamePlaceholder),
				})
			})
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				uiLabel(c, s.tr(i18n.ToolsServerAddr))
				field.Input(c, &s.ServerDraft.Addr, field.InputProps{Variant: field.InputFilled,
					Placeholder: s.tr(i18n.ToolsServerAddrPlaceholder),
				})
			})
			btn := uiButton(c, s.tr(i18n.ActionAdd), 32)
			if btn.Clicked() {
				s.addServer()
			}
		})
	})
}

// tunnelControls 绘制 EasyTier 组网输入与启动按钮。
func (s *State) tunnelControls(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	status := s.tr(i18n.ToolsTunnelStopped)
	color := tk.TextTertiary
	if s.Tunnel.Running {
		status = s.tr(i18n.ToolsTunnelRunning)
		color = tk.Primary
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, status).FontSize(12).FontWeight(600).TextColor(color)
		if s.Tunnel.Network != "" {
			ui.Text(c, s.Tunnel.Network).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
		}
	})
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			uiLabel(c, s.tr(i18n.ToolsTunnelNetwork))
			field.Input(c, &s.TunnelNetwork, field.InputProps{Variant: field.InputFilled,
				Placeholder: s.tr(i18n.ToolsTunnelPlaceholder),
			})
		})
		if s.Tunnel.Running {
			stop := uiButtonSecondary(c, s.tr(i18n.ActionLeaveTunnel))
			if stop.Clicked() {
				s.stopTunnel()
			}
		} else {
			btn := uiButton(c, s.tr(i18n.ActionTunnel), 32)
			if btn.Clicked() {
				s.startTunnel()
			}
		}
	})
	uiHint(c, s.tr(i18n.ToolsTunnelHint))

	// 组网设置：EasyTier 密钥与 easytier-core 路径（密钥只写不回显）。
	uiDivider(c)
	uiLabel(c, s.tr(i18n.ToolsTunnelSettings))
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		if s.Tunnel.KeySet {
			uiHint(c, s.tr(i18n.ToolsTunnelKeySet))
		} else {
			uiHint(c, s.tr(i18n.ToolsTunnelKeyUnset))
		}
		if s.Tunnel.Binary != "" {
			ui.Text(c, s.Tunnel.Binary).FontSize(11.5).TextColor(tk.TextTertiary).SingleLine()
		} else {
			uiHint(c, s.tr(i18n.ToolsTunnelBinaryAuto))
		}
	})
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			uiLabel(c, s.tr(i18n.ToolsTunnelKey))
			field.Input(c, &s.TunnelKeyDraft, field.InputProps{Variant: field.InputFilled,
				Placeholder: s.tr(i18n.ToolsTunnelKeyPlaceholder),
			})
		})
		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			uiLabel(c, s.tr(i18n.ToolsTunnelBinary))
			field.Input(c, &s.TunnelBinaryDraft, field.InputProps{Variant: field.InputFilled,
				Placeholder: s.tr(i18n.ToolsTunnelBinaryPlaceholder),
			})
		})
		save := uiButtonSecondary(c, s.tr(i18n.ToolsTunnelSave))
		if save.Clicked() {
			s.saveTunnelSettings()
		}
	})
}

// serverEditRow 绘制服务器编辑行：名称与地址输入、保存与取消。
func (s *State) serverEditRow(c *ui.Context) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.End).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			uiLabel(c, s.tr(i18n.ToolsServerName))
			field.Input(c, &s.ServerEditDraft.Name, field.InputProps{Variant: field.InputFilled})
		})
		ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
			uiLabel(c, s.tr(i18n.ToolsServerAddr))
			field.Input(c, &s.ServerEditDraft.Addr, field.InputProps{Variant: field.InputFilled})
		})
		save := uiButton(c, s.tr(i18n.ActionSave), 32)
		if save.Clicked() {
			s.saveServerEdit()
		}
		cancel := uiButtonSecondary(c, s.tr(i18n.ActionCancel))
		if cancel.Clicked() {
			s.cancelServerEdit()
		}
	})
}

// roomControls 标注房间功能开发中，暂不提供入口。
func (s *State) roomControls(c *ui.Context) {
	uiLabel(c, s.tr(i18n.ToolsRoomTitle))
	uiHint(c, s.tr(i18n.ToolsRoomHint))
}
