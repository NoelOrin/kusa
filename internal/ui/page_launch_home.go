package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
	"github.com/NoelOrin/kusa/internal/ui/motion"
)

// homepageCardVisible 判断在当前主页预设下某张卡片是否显示。
func (s *State) homepageCardVisible(card string) bool {
	preset := s.Settings.HomepagePreset
	if preset == "" {
		preset = "standard"
	}
	switch preset {
	case "minimal":
		return card == "continue" || card == "recent"
	case "news":
		return card == "announcement" || card == "update" || card == "tips" || card == "logs"
	}
	switch card {
	case "continue":
		return s.Settings.HomepageShowContinue
	case "recent":
		return s.Settings.HomepageShowRecent
	case "announcement":
		return s.Settings.HomepageShowAnnouncement
	case "update":
		return s.Settings.HomepageShowUpdate
	case "tips":
		return s.Settings.HomepageShowTips && s.Settings.ShowTrivia
	case "logs":
		return s.Settings.HomepageShowLogs
	}
	return false
}

// ensureSkinImage 为当前活跃账号按需拉取并解码皮肤纹理。
func (s *State) ensureSkinImage() {
	active := s.ActiveAccountID
	if active == "" || s.Commands.GetAccountSkinImage == nil {
		return
	}
	if s.skinImageFor == active || s.skinImageLoading {
		return
	}
	s.skinImageFor = active
	s.skinImageLoading = true
	s.skinImageErr = ""
	s.skinBitmap = nil
	s.spawn(func(ctx context.Context) error {
		data, err := s.Commands.GetAccountSkinImage(ctx, active)
		if err == nil {
			if bm, derr := ui.DecodeBitmap(data); derr == nil {
				s.skinBitmap = bm.Pixelated()
			}
		}
		return err
	}, func(err error) {
		s.skinImageLoading = false
		if err != nil {
			s.skinImageErr = err.Error()
			s.skinBitmap = nil
		}
	})
}

// accountByID 查找账号视图。
func (s *State) accountByID(id string) (AccountView, bool) {
	for _, acc := range s.Accounts {
		if acc.ID == id {
			return acc, true
		}
	}
	return AccountView{}, false
}

// sessionFor 返回指定实例的会话快照。
func (s *State) sessionFor(instance string) (SessionView, bool) {
	for _, sess := range s.Sessions {
		if sess.Instance == instance {
			return sess, true
		}
	}
	return SessionView{}, false
}

// launchStageLabel 返回启动阶段的可读文案。
func (s *State) launchStageLabel(stage string) string {
	switch stage {
	case "resolve":
		return s.tr(i18n.HomeStageResolve)
	case "preflight":
		return s.tr(i18n.HomeStagePreflight)
	case "java":
		return s.tr(i18n.HomeStageJava)
	case "prelaunch":
		return s.tr(i18n.HomeStagePrelaunch)
	case "starting":
		return s.tr(i18n.HomeStageStarting)
	case "log_seen":
		return s.tr(i18n.HomeStageLogSeen)
	case "user_set":
		return s.tr(i18n.HomeStageUserSet)
	case "lwjgl":
		return s.tr(i18n.HomeStageLwjgl)
	case "openal":
		return s.tr(i18n.HomeStageOpenAL)
	case "textures":
		return s.tr(i18n.HomeStageTextures)
	}
	return s.tr(i18n.HomeStageStarting)
}

// viewLaunchAccountCard 绘制启动页顶部账号/角色/皮肤与启动状态卡。
func (s *State) viewLaunchAccountCard(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	acc, found := s.accountByID(s.ActiveAccountID)
	if !found && len(s.Accounts) > 0 {
		acc, found = s.Accounts[0], true
	}
	uiCard(c, s.tr(i18n.HomeAccountTitle), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			if found && s.skinBitmap != nil && s.skinImageFor == acc.ID {
				bm := s.skinBitmap
				box := ui.Box(c).Size(56, 56).Shrink(0).Radius(14).Background(tk.PrimaryFillQuaternary).Clip()
				box.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(r, tk.PrimaryFillQuaternary, 14)
					dst := ui.Rect{X: r.X + 6, Y: r.Y + 6, W: r.W - 12, H: r.H - 12}
					p.ImageRegion(bm, ui.Rect{X: 8, Y: 8, W: 8, H: 8}, dst, ui.ImageOptions{})
				})
			} else if found {
				uiAvatar(c, acc.Username, 56)
			}
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				name := acc.Username
				if name == "" {
					name = s.AccountName
				}
				ui.Text(c, name).FontSize(16).FontWeight(700).TextColor(tk.Text).SingleLine()
				if found {
					meta := s.accountMethodLabel(acc.Method) + " · " + acc.UUID
					ui.Text(c, meta).FontSize(11.5).TextColor(tk.TextTertiary).SingleLine()
				} else {
					uiHint(c, s.tr(i18n.HomeAccountNone))
				}
				stage := s.tr(i18n.HomeStageIdle)
				sess, running := s.sessionFor(s.SelectedInstance)
				if running && (sess.State == "starting" || sess.State == "running") {
					stage = s.launchStageLabel(s.LaunchStages[s.SelectedInstance])
				}
				ui.Text(c, s.tr(i18n.HomeLaunchStatus)+": "+stage).FontSize(11.5).TextColor(tk.TextSecondary).SingleLine()
			})
			ui.Row(c).Gap(8).Shrink(0).Children(func() {
				manage := uiButtonSecondary(c, s.tr(i18n.HomeAccountManage))
				if manage.Clicked() {
					s.Select(PageAccounts)
				}
				if sess, ok := s.sessionFor(s.SelectedInstance); ok && (sess.State == "starting" || sess.State == "running") {
					cancel := uiButtonSecondary(c, s.tr(i18n.HomeCancelLaunch))
					if cancel.Clicked() {
						s.endSession(s.SelectedInstance, false)
					}
				}
			})
		})
	})
}

// viewLaunchContinueCard 绘制「继续游戏」卡片。
func (s *State) viewLaunchContinueCard(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	inst, ok := s.selectedInstanceView()
	if !ok {
		return
	}
	uiCard(c, s.tr(i18n.HomeContinue), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(11).Children(func() {
			uiAvatar(c, inst.Name, 42)
			ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
				ui.Text(c, inst.Name).FontSize(17).FontWeight(700).LetterSpacing(-0.2).
					TextColor(tk.Text).SingleLine()
				meta := instanceVersionLine(inst)
				if inst.ModCount > 0 {
					meta += " · " + fmt.Sprintf(s.tr(i18n.InstancesModCountShort), inst.ModCount)
				}
				if inst.Group != "" {
					meta += " · " + s.tr(i18n.InstancesGroup) + ": " + inst.Group
				}
				ui.Text(c, meta).FontSize(10).TextColor(tk.TextTertiary).SingleLine()
			})
			art := ui.Row(c).Size(78, 54).Shrink(0).Radius(14).Background(tk.PrimaryFillQuaternary)
			artColor := art.AnimateColor("art-color", tk.Primary, motion.ThemeColor)
			art.Draw(func(p *ui.Painter, r ui.Rect) {
				drawHalftoneMeadow(p, ui.Rect{X: r.X + 8, Y: r.Y + 6, W: r.W - 16, H: r.H - 12}, artColor)
			})
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			launch := uiPlayButton(c, s.tr(i18n.ActionLaunch), 34)
			if launch.Clicked() {
				s.launchSelected()
			}
			settings := uiButtonSecondary(c, s.tr(i18n.ActionInstanceSettings))
			if settings.Clicked() {
				s.Select(PageInstanceSettings)
			}
		})
	})
}

// viewLaunchRecentCard 绘制最近实例卡片。
func (s *State) viewLaunchRecentCard(c *ui.Context) {
	uiCardWithIcon(c, iconSun, s.tr(i18n.HomeRecent), func() {
		if len(s.Instances) == 0 {
			uiHint(c, s.tr(i18n.HomeNoRecent))
			return
		}
		for i, inst := range s.Instances {
			if i >= 5 {
				break
			}
			inst := inst
			s.instanceListRow(c, inst, s.SelectedInstance == inst.Name, func() {
				s.SelectedInstance = inst.Name
			})
		}
	})
}

// viewLaunchAnnouncementCard 绘制墨色公告卡。
func (s *State) viewLaunchAnnouncementCard(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	uiCardInk(c, s.tr(i18n.HomeAnnouncement), func() {
		ui.Text(c, s.announcementText()).FontSize(11.5).
			TextColor(tint(tk.BgBase, 0.72)).LineHeight(1.7)
		if s.Commands.FetchAnnouncement != nil {
			label := s.tr(i18n.HomeAnnouncementRefresh)
			if s.announcementLoading {
				label = s.tr(i18n.HomeAnnouncementRefreshing)
			}
			refresh := ui.ButtonBase(c).Row().AlignItems(ui.Center).Padding(2, 8, 2, 8).
				Radius(999).Background(tint(tk.BgBase, 0.14)).Cursor(ui.CursorPointer).
				Transition(motion.Fade)
			if refresh.Hovered() {
				refresh = refresh.Background(tint(tk.BgBase, 0.24))
			}
			refresh.Children(func() {
				ui.Text(c, label).FontSize(10.5).FontWeight(600).
					TextColor(tint(tk.BgBase, 0.85)).SingleLine()
			})
			if refresh.Clicked() {
				s.refreshAnnouncement()
			}
			motion.Pressable(refresh)
		}
	})
}

// viewLaunchUpdateCard 绘制更新提示卡片。
func (s *State) viewLaunchUpdateCard(c *ui.Context) {
	if !s.Update.Available {
		return
	}
	uiCard(c, s.tr(i18n.HomeUpdateAvailable), func() {
		text := s.Update.Version
		if s.Update.Notes != "" {
			text += " · " + s.Update.Notes
		}
		uiValue(c, text)
	})
}

// viewLaunchTipsCard 绘制提示卡片。
func (s *State) viewLaunchTipsCard(c *ui.Context) {
	uiCard(c, s.tr(i18n.LaunchHintTitle), func() {
		uiValue(c, s.tr(i18n.LaunchHintBody))
	})
}

// viewLaunchLogsCard 绘制最近日志卡片。
func (s *State) viewLaunchLogsCard(c *ui.Context) {
	if len(s.RecentLog) == 0 {
		return
	}
	uiCard(c, s.tr(i18n.LaunchLogTitle), func() {
		lines := tailLines(s.RecentLog, 10)
		ui.Column(c).Gap(2).Children(func() {
			for _, line := range lines {
				ui.Text(c, fmt.Sprintf("%d  %s", line.Seq, line.Line)).FontSize(12).
					TextColor(lobetheme.TokensOf(c).TextSecondary).SingleLine()
			}
		})
		link := uiLinkButton(c, s.tr(i18n.NavLogs))
		if link.Clicked() {
			s.Select(PageLogs)
		}
	})
}

// ensureHomepageCustom 按需读取自定义主页文本文件。
func (s *State) ensureHomepageCustom() {
	path := strings.TrimSpace(s.Settings.HomepageCustomPath)
	if s.Settings.HomepagePreset != "custom" || path == "" || s.Commands.ReadTextFile == nil {
		s.homepageCustomFor = path
		return
	}
	if s.homepageCustomFor == path || s.homepageCustomLoading {
		return
	}
	s.homepageCustomFor = path
	s.homepageCustomLoading = true
	s.homepageCustomErr = ""
	s.homepageCustom = ""
	var content string
	s.spawn(func(ctx context.Context) error {
		v, err := s.Commands.ReadTextFile(ctx, path)
		if err == nil {
			content = v
		}
		return err
	}, func(err error) {
		s.homepageCustomLoading = false
		if err != nil {
			s.homepageCustomErr = err.Error()
			return
		}
		s.homepageCustom = content
	})
}

// viewLaunchCustomHomepage 绘制自定义 Markdown 文本主页（按行展示）。
func (s *State) viewLaunchCustomHomepage(c *ui.Context) {
	s.ensureHomepageCustom()
	tk := lobetheme.TokensOf(c)
	uiCard(c, s.tr(i18n.HomeCustomHomepage), func() {
		switch {
		case s.homepageCustomLoading:
			uiHint(c, s.tr(i18n.HomeCustomLoading))
		case s.homepageCustomErr != "":
			uiHint(c, s.homepageCustomErr)
		case strings.TrimSpace(s.homepageCustom) == "":
			uiHint(c, s.tr(i18n.HomeCustomEmpty))
		default:
			for _, raw := range strings.Split(s.homepageCustom, "\n") {
				line := strings.TrimSpace(raw)
				if line == "" {
					continue
				}
				if strings.HasPrefix(line, "#") {
					ui.Text(c, strings.TrimSpace(strings.TrimLeft(line, "#"))).FontSize(15).FontWeight(700).TextColor(tk.Text)
					continue
				}
				ui.Text(c, strings.TrimPrefix(line, "- ")).FontSize(12.5).LineHeight(1.7).TextColor(tk.TextSecondary)
			}
		}
	})
}

// applyLauncherVisibility 根据会话起止与可见性设置隐藏/恢复启动器窗口。
func (s *State) applyLauncherVisibility() {
	running := false
	for _, sess := range s.Sessions {
		if sess.State == "starting" || sess.State == "running" {
			running = true
			break
		}
	}
	if s.win == nil {
		s.hadSessions = running
		return
	}
	v := s.Settings.LauncherVisibility
	if running && !s.hadSessions && v != "" && v != "keep" {
		switch v {
		case "hideAndReopen":
			s.win.Hide()
		case "minimizeAndReopen":
			s.win.Minimize()
		}
		s.hiddenByLaunch = true
	}
	if !running && s.hadSessions && s.hiddenByLaunch {
		s.win.Show()
		s.hiddenByLaunch = false
	}
	s.hadSessions = running
}
