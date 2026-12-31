package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// loadAccounts 异步加载账号列表。
func (s *State) loadAccounts() {
	if s.Commands.ListAccounts == nil {
		return
	}
	if s.accountsLoading {
		return
	}
	s.accountsLoading = true
	var accounts []AccountView
	var active string
	s.spawn(func(ctx context.Context) error {
		var err error
		accounts, active, err = s.Commands.ListAccounts(ctx)
		return err
	}, func(err error) {
		s.accountsLoading = false
		if err != nil {
			return
		}
		s.accountsLoaded = true
		s.Accounts = accounts
		s.ActiveAccountID = active
		s.applyActiveAccount()
	})
}

// applyActiveAccount 把活跃账号同步到启动页显示。
func (s *State) applyActiveAccount() {
	for _, acc := range s.Accounts {
		if acc.ID == s.ActiveAccountID {
			s.AccountName = acc.Username
			return
		}
	}
}

// loginAccount 按登录草稿异步登录账号。
func (s *State) loginAccount() {
	d := s.AccountDraft
	s.AccountDeviceCode = nil
	var logged AccountView
	s.spawn(func(ctx context.Context) error {
		var err error
		logged, err = s.Commands.LoginAccount(ctx, d.Method, strings.TrimSpace(d.Username), d.Password, strings.TrimSpace(d.Server))
		return err
	}, func(err error) {
		s.AccountDeviceCode = nil
		if err != nil {
			return
		}
		updated := false
		for i := range s.Accounts {
			if s.Accounts[i].ID == logged.ID {
				s.Accounts[i] = logged
				updated = true
				break
			}
		}
		if !updated {
			s.Accounts = append(s.Accounts, logged)
		}
		s.ActiveAccountID = logged.ID
		s.AccountName = logged.Username
		s.AccountDraft.Password = ""
		s.accountsLoaded = true
		s.loadAccounts()
	})
}

// setActiveAccount 切换活跃账号。
func (s *State) setActiveAccount(id string) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SetActiveAccount == nil {
			return errActionUnavailable
		}
		if err := s.Commands.SetActiveAccount(ctx, id); err != nil {
			return err
		}
		s.ActiveAccountID = id
		s.applyActiveAccount()
		return nil
	})
}

// logoutAccount 注销账号并重新加载列表。
func (s *State) logoutAccount(id string) {
	s.askConfirm(ConfirmDialog{
		Title:        s.tr(i18n.ModalLogoutTitle),
		Body:         fmt.Sprintf(s.tr(i18n.ModalLogoutBody), id),
		ConfirmLabel: s.tr(i18n.AccountLogout),
		Level:        NoticeWarning,
		OnConfirm:    func() { s.doLogoutAccount(id) },
	})
}

// doLogoutAccount 执行已确认的注销动作。
func (s *State) doLogoutAccount(id string) {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.LogoutAccount == nil {
			return errActionUnavailable
		}
		if err := s.Commands.LogoutAccount(ctx, id); err != nil {
			return err
		}
		if s.ActiveAccountID == id {
			s.ActiveAccountID = ""
		}
		s.accountsLoaded = false
		s.loadAccounts()
		return nil
	})
}

// loadAccountSkin 异步获取指定账号的当前皮肤信息。
func (s *State) loadAccountSkin(id string) {
	if id == "" || s.skinLoading {
		return
	}
	if s.Commands.GetAccountSkin == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	s.skinLoading = true
	var skin AccountSkinView
	s.spawn(func(ctx context.Context) error {
		var err error
		skin, err = s.Commands.GetAccountSkin(ctx, id)
		return err
	}, func(err error) {
		s.skinLoading = false
		if err != nil {
			return
		}
		s.AccountSkin = skin
		s.skinFor = id
		if skin.Model == "slim" || skin.Model == "classic" {
			s.AccountSkinDraft.Model = skin.Model
		}
	})
}

// uploadAccountSkin 选择本地 PNG 并异步上传到指定账号。
func (s *State) uploadAccountSkin(id string) {
	if id == "" || s.skinUploading {
		return
	}
	if s.Commands.UploadAccountSkin == nil || s.Commands.SelectPNGFile == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	var path string
	s.invoke(func(ctx context.Context) error {
		var err error
		path, err = s.Commands.SelectPNGFile(ctx)
		return err
	})
	if path == "" {
		return
	}
	model := s.AccountSkinDraft.Model
	if model != "slim" && model != "classic" {
		model = "classic"
	}
	s.skinUploading = true
	s.spawn(func(ctx context.Context) error {
		return s.Commands.UploadAccountSkin(ctx, id, path, model)
	}, func(err error) {
		s.skinUploading = false
		if err == nil {
			s.loadAccountSkin(id)
		}
	})
}
