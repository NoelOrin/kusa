package ui

import (
	"fmt"
	"image"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"

	"github.com/NoelOrin/kusa/internal/secrets"
	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// viewAccounts 绘制账号管理页：账号列表、切换/注销与登录表单。
func (s *State) viewAccounts(c *ui.Context) {
	tk := lobetheme.TokensOf(c)
	if !s.accountsLoaded && !s.accountsLoading && s.Commands.ListAccounts != nil {
		s.loadAccounts()
	}
	uiCard(c, s.tr(i18n.AccountsTitle), func() {
		if len(s.Accounts) == 0 {
			uiHint(c, s.tr(i18n.AccountsEmpty))
			return
		}
		for _, acc := range s.Accounts {
			acc := acc
			row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				uiAvatar(c, acc.Username, 32)
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, acc.Username).FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine()
						if acc.ID == s.ActiveAccountID {
							ui.Text(c, s.tr(i18n.AccountActive)).FontSize(11).FontWeight(600).TextColor(tk.Primary)
						}
					})
					ui.Text(c, s.accountMethodLabel(acc.Method)+" · "+acc.UUID).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
				})
				if acc.ID != s.ActiveAccountID {
					use := uiButtonSecondary(c, s.tr(i18n.AccountUse))
					if use.Clicked() {
						s.setActiveAccount(acc.ID)
					}
				}
				skin := uiButtonSecondary(c, s.tr(i18n.AccountSkinView))
				if skin.Clicked() {
					s.loadAccountSkin(acc.ID)
				}
				out := uiButtonSecondary(c, s.tr(i18n.AccountLogout))
				if out.Clicked() {
					s.logoutAccount(acc.ID)
				}
			})
			items := []overlay.MenuItem{}
			if acc.ID != s.ActiveAccountID {
				items = append(items, overlay.MenuItem{Key: "use", Label: s.tr(i18n.AccountUse)})
			}
			items = append(items, overlay.MenuItem{Key: "skin", Label: s.tr(i18n.AccountSkinView)})
			items = append(items,
				overlay.MenuItem{Key: "logout", Label: s.tr(i18n.AccountLogout), Danger: true},
			)
			s.attachMenu(c, row, items, func(key string) {
				switch key {
				case "use":
					s.setActiveAccount(acc.ID)
				case "skin":
					s.loadAccountSkin(acc.ID)
				case "logout":
					s.logoutAccount(acc.ID)
				}
			})
		}
	})

	uiCard(c, s.tr(i18n.AccountSkinTitle), func() {
		if s.skinFor == "" {
			uiHint(c, s.tr(i18n.AccountSkinHint))
			return
		}
		var account AccountView
		found := false
		for _, acc := range s.Accounts {
			if acc.ID == s.skinFor {
				account, found = acc, true
				break
			}
		}
		if !found {
			uiHint(c, s.tr(i18n.AccountSkinHint))
			return
		}
		uiLabel(c, s.tr(i18n.AccountSkinCurrent)+" · "+account.Username)
		if s.skinLoading {
			uiHint(c, s.tr(i18n.AccountSkinLoading))
		} else {
			model := s.tr(i18n.AccountSkinModelClassic)
			if s.AccountSkin.Model == "slim" {
				model = s.tr(i18n.AccountSkinModelSlim)
			}
			s.detailRow(c, i18n.AccountSkinSource, s.accountMethodLabel(account.Method))
			s.detailRow(c, i18n.AccountSkinModel, model)
			if s.AccountSkin.TextureURL != "" {
				s.detailRow(c, i18n.AccountSkinTexture, s.AccountSkin.TextureURL)
			}
			if s.AccountSkin.CapeURL != "" {
				s.detailRow(c, i18n.AccountSkinCape, s.AccountSkin.CapeURL)
			}
			if account.Method == "offline" {
				uiHint(c, s.tr(i18n.AccountSkinOfflineHint))
			}
			if s.AccountSkin.TextureURL == "" {
				uiHint(c, s.tr(i18n.AccountSkinNone))
			} else {
				s.ensureSkinPreview(account.ID)
				uiLabel(c, s.tr(i18n.AccountSkinPreview))
				img := s.skinPreviewImage
				showImg := img != nil && s.skinPreviewFor == account.ID
				tk := lobetheme.TokensOf(c)
				ui.Box(c).Size(skinPreviewW, skinPreviewH).Shrink(0).Radius(12).Clip().Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(r, tk.PrimaryFillQuaternary, 12)
					var src image.Image
					if showImg {
						src = img
					}
					drawSkinIsometric(p, r, src, s.AccountSkin.Model == "slim")
				})
			}
		}
		uiDivider(c)
		if account.Method != "microsoft" && account.Method != "offline" {
			uiHint(c, s.tr(i18n.AccountSkinUploadUnsupported))
			return
		}
		uiLabel(c, s.tr(i18n.AccountSkinModel))
		field.Select(c, &s.AccountSkinDraft.Model, field.SelectProps{Variant: field.InputFilled,
			Options: []field.SelectOption{
				{Value: "classic", Label: s.tr(i18n.AccountSkinModelClassic)},
				{Value: "slim", Label: s.tr(i18n.AccountSkinModelSlim)},
			},
		})
		label := s.tr(i18n.AccountSkinUpload)
		if s.skinUploading {
			label = s.tr(i18n.AccountSkinUploading)
		}
		upload := uiButton(c, label, 32)
		if upload.Clicked() {
			s.uploadAccountSkin(account.ID)
		}
		if account.Method == "offline" {
			uiHint(c, s.tr(i18n.AccountSkinOfflineHint))
		} else {
			uiHint(c, s.tr(i18n.AccountSkinUploadHint))
		}
	})

	uiCard(c, s.tr(i18n.AccountLoginTitle), func() {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			uiLabel(c, s.tr(i18n.AccountMethod))
			field.Select(c, &s.AccountDraft.Method, field.SelectProps{Variant: field.InputFilled,
				Options: []field.SelectOption{
					{Value: "offline", Label: s.tr(i18n.AccountMethodOffline)},
					{Value: "microsoft", Label: s.tr(i18n.AccountMethodMicrosoft)},
					{Value: "yggdrasil", Label: s.tr(i18n.AccountMethodYggdrasil)},
				},
			})
		})
		switch s.AccountDraft.Method {
		case "offline":
			s.formField(c, i18n.AccountUsername, func() {
				field.Input(c, &s.AccountDraft.Username, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.AccountUsernamePlaceholder)})
			})
			uiHint(c, s.tr(i18n.AccountOfflineHint))
		case "microsoft":
			if secrets.MSClientIDValue() == "" {
				uiHint(c, s.tr(i18n.AccountMicrosoftUnconfigured))
			} else {
				uiHint(c, s.tr(i18n.AccountMicrosoftHint))
			}
		case "yggdrasil":
			s.formField(c, i18n.AccountUsername, func() {
				field.Input(c, &s.AccountDraft.Username, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.AccountUsernamePlaceholder)})
			})
			s.formField(c, i18n.AccountPassword, func() {
				field.Input(c, &s.AccountDraft.Password, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.AccountPasswordPlaceholder)})
			})
			s.formField(c, i18n.AccountServerPreset, func() {
				field.Select(c, &s.AccountDraft.ServerPreset, field.SelectProps{Variant: field.InputFilled,
					Options: []field.SelectOption{
						{Value: "", Label: s.tr(i18n.AccountServerPresetCustom)},
						{Value: "littleskin", Label: "LittleSkin"},
						{Value: "elyby", Label: "Ely.by"},
					},
				})
				if url, ok := yggdrasilPresetURL(s.AccountDraft.ServerPreset); ok && s.accountPresetApplied != s.AccountDraft.ServerPreset {
					s.accountPresetApplied = s.AccountDraft.ServerPreset
					s.AccountDraft.Server = url
				}
			})
			s.formField(c, i18n.AccountServer, func() {
				field.Input(c, &s.AccountDraft.Server, field.InputProps{Variant: field.InputFilled, Placeholder: s.tr(i18n.AccountServerPlaceholder)})
			})
		}
		if s.AccountDeviceCode != nil && s.AccountDraft.Method == "microsoft" {
			uiHint(c, fmt.Sprintf(s.tr(i18n.AccountDeviceCodeHint), s.AccountDeviceCode.VerificationURL, s.AccountDeviceCode.UserCode))
		}
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			btn := uiButton(c, s.tr(i18n.AccountLogin), 32)
			if btn.Clicked() {
				s.loginAccount()
			}
		})
	})
}

// yggdrasilPresetURL 返回 Yggdrasil 验证服务器预设对应的 API 根地址。
func yggdrasilPresetURL(preset string) (string, bool) {
	switch preset {
	case "littleskin":
		return "https://littleskin.cn/api/yggdrasil", true
	case "elyby":
		return "https://authserver.ely.by/api/authlib-injector", true
	default:
		return "", false
	}
}

// accountMethodLabel 返回认证方式的中文展示名。
func (s *State) accountMethodLabel(method string) string {
	switch method {
	case "microsoft":
		return s.tr(i18n.AccountMethodMicrosoft)
	case "yggdrasil":
		return s.tr(i18n.AccountMethodYggdrasil)
	default:
		return s.tr(i18n.AccountMethodOffline)
	}
}
