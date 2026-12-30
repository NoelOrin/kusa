package ui

import (
	"context"
	"strings"
)

// maxConcurrentServerPings 是自动 Ping 的最大并发数。
const maxConcurrentServerPings = 4

// importMod 选择本地 mod 文件并异步导入当前实例。
func (s *State) importMod() {
	name := s.InstanceSettingsDraft.Name
	if name == "" {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectFile == nil {
			return errActionUnavailable
		}
		path, err := s.Commands.SelectFile(ctx)
		if err != nil || path == "" {
			return err
		}
		s.spawn(func(ctx context.Context) error {
			if s.Commands.ImportMod == nil {
				return errActionUnavailable
			}
			return s.Commands.ImportMod(ctx, name, path)
		}, func(err error) {
			if err == nil {
				s.instanceModsFor = ""
				s.loadInstanceMods()
			}
		})
		return nil
	})
}

// deleteMod 删除实例的 mod 并刷新列表。
func (s *State) deleteMod(mod ModView) {
	name := s.InstanceSettingsDraft.Name
	if name == "" {
		return
	}
	var trash func(context.Context) error
	if s.Commands.TrashMod != nil {
		trash = func(ctx context.Context) error { return s.Commands.TrashMod(ctx, name, mod.FileName) }
	}
	permanent := func(ctx context.Context) error {
		if s.Commands.DeleteMod == nil {
			return errActionUnavailable
		}
		return s.Commands.DeleteMod(ctx, name, mod.FileName)
	}
	s.confirmTrash(mod.FileName, trash, permanent, func() {
		s.instanceModsFor = ""
		s.loadInstanceMods()
	})
}

// openModsDir 在文件管理器中打开当前实例的 mods 目录。
func (s *State) openModsDir() {
	if s.InstanceSettingsDraft.ModsDir == "" {
		return
	}
	s.reveal(s.InstanceSettingsDraft.ModsDir)
}

// deleteSave 删除指定存档并从当前列表移除。
func (s *State) deleteSave(id string) {
	name := s.SelectedInstance
	if name == "" {
		return
	}
	var trash func(context.Context) error
	if s.Commands.TrashSave != nil {
		trash = func(ctx context.Context) error { return s.Commands.TrashSave(ctx, name, id) }
	}
	permanent := func(ctx context.Context) error {
		if s.Commands.DeleteSave == nil {
			return errActionUnavailable
		}
		return s.Commands.DeleteSave(ctx, name, id)
	}
	s.confirmTrash(id, trash, permanent, func() {
		kept := s.Saves[:0]
		for _, save := range s.Saves {
			if save.ID != id {
				kept = append(kept, save)
			}
		}
		s.Saves = kept
	})
}

// exportSave 选择备份路径并异步导出指定存档。
func (s *State) exportSave(save SaveView) {
	name := s.SelectedInstance
	if name == "" {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectSavePath == nil {
			return errActionUnavailable
		}
		dest, err := s.Commands.SelectSavePath(ctx, save.ID+".zip")
		if err != nil || dest == "" {
			return err
		}
		s.spawn(func(ctx context.Context) error {
			if s.Commands.ExportSave == nil {
				return errActionUnavailable
			}
			return s.Commands.ExportSave(ctx, name, save.ID, dest)
		}, nil)
		return nil
	})
}

// autoPingServers 为尚未 Ping 的服务器发起异步 Ping，限制同时在途的数量。
//
// 自动 Ping 在后台执行，成功或失败都只更新对应服务器条目，不阻塞界面。
func (s *State) autoPingServers() {
	if s.Commands.PingServer == nil {
		return
	}
	if s.serverPinging == nil {
		s.serverPinging = map[int64]bool{}
	}
	if s.serverPinged == nil {
		s.serverPinged = map[int64]string{}
	}
	for _, srv := range s.Servers {
		if srv.ID == 0 || strings.TrimSpace(srv.Addr) == "" {
			continue
		}
		if s.serverPinging[srv.ID] || s.serverPinged[srv.ID] == srv.Addr {
			continue
		}
		if len(s.serverPinging) >= maxConcurrentServerPings {
			return
		}
		id, addr := srv.ID, srv.Addr
		s.serverPinging[id] = true
		s.serverPinged[id] = addr
		var view ServerView
		s.spawn(func(ctx context.Context) error {
			var err error
			view, err = s.Commands.PingServer(ctx, id, addr)
			return err
		}, func(err error) {
			delete(s.serverPinging, id)
			if err != nil {
				return
			}
			if s.serverAddrByID(id) != addr {
				return
			}
			s.applyServerPing(view)
		})
	}
}

// serverAddrByID 返回指定 id 的当前服务器地址。
func (s *State) serverAddrByID(id int64) string {
	for _, srv := range s.Servers {
		if srv.ID == id {
			return srv.Addr
		}
	}
	return ""
}

// saveServerEdit 提交服务器编辑并退出编辑态。
func (s *State) saveServerEdit() {
	id := s.ServerEditID
	if id == 0 {
		return
	}
	draft := s.ServerEditDraft
	s.invoke(func(ctx context.Context) error {
		if s.Commands.UpdateServer == nil {
			return errActionUnavailable
		}
		if err := s.Commands.UpdateServer(ctx, id, draft.Name, draft.Addr); err != nil {
			return err
		}
		s.ServerEditID = 0
		s.ServerEditDraft = ServerDraft{}
		delete(s.serverPinged, id)
		return nil
	})
}

// cancelServerEdit 取消服务器编辑。
func (s *State) cancelServerEdit() {
	s.ServerEditID = 0
	s.ServerEditDraft = ServerDraft{}
}

// deleteServer 删除服务器并同步本地列表与 Ping 状态。
func (s *State) deleteServer(id int64) {
	if id == 0 {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.DeleteServer == nil {
			return errActionUnavailable
		}
		if err := s.Commands.DeleteServer(ctx, id); err != nil {
			return err
		}
		kept := s.Servers[:0]
		for _, srv := range s.Servers {
			if srv.ID != id {
				kept = append(kept, srv)
			}
		}
		s.Servers = kept
		delete(s.serverPinged, id)
		delete(s.serverPinging, id)
		if s.ServerEditID == id {
			s.cancelServerEdit()
		}
		return nil
	})
}

// copyServerAddr 把服务器地址复制到系统剪贴板。
func (s *State) copyServerAddr(addr string) {
	if strings.TrimSpace(addr) == "" {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.CopyServerAddr == nil {
			return errActionUnavailable
		}
		return s.Commands.CopyServerAddr(ctx, addr)
	})
}

// importInstance 选择实例压缩包并异步导入，成功后选中新实例。
func (s *State) importInstance() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectFile == nil {
			return errActionUnavailable
		}
		path, err := s.Commands.SelectFile(ctx)
		if err != nil || path == "" {
			return err
		}
		var imported string
		s.spawn(func(ctx context.Context) error {
			if s.Commands.ImportInstance == nil {
				return errActionUnavailable
			}
			name, err := s.Commands.ImportInstance(ctx, path)
			if err == nil {
				imported = name
			}
			return err
		}, func(err error) {
			if err != nil || imported == "" {
				return
			}
			s.invoke(func(ctx context.Context) error {
				if s.Commands.RefreshInstances == nil {
					return errActionUnavailable
				}
				if err := s.Commands.RefreshInstances(ctx); err != nil {
					return err
				}
				if s.Settings.AutoSelectInstance {
					s.SelectedInstance = imported
				}
				return nil
			})
		})
		return nil
	})
}

// copyInstance 按草稿把当前实例复制为新名称并切换到副本。
func (s *State) copyInstance() {
	from := s.InstanceSettingsDraft.Name
	to := strings.TrimSpace(s.InstanceSettingsDraft.CopyName)
	if from == "" || to == "" || to == from {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.CopyInstance == nil {
			return errActionUnavailable
		}
		if err := s.Commands.CopyInstance(ctx, from, to); err != nil {
			return err
		}
		s.SelectedInstance = to
		s.InstanceSettingsDraft.Name = to
		s.InstanceSettingsDraft.NewName = to
		s.InstanceSettingsDraft.CopyName = ""
		s.instanceSettingsSeen = InstanceView{}
		s.instanceModsFor = ""
		return nil
	})
}

// exportModpack 选择路径并把当前实例的 mods/config 导出为整合包 zip。
func (s *State) exportModpack() {
	name := s.InstanceSettingsDraft.Name
	if name == "" {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectSavePath == nil {
			return errActionUnavailable
		}
		dest, err := s.Commands.SelectSavePath(ctx, name+"-modpack.zip")
		if err != nil || dest == "" {
			return err
		}
		s.spawn(func(ctx context.Context) error {
			if s.Commands.ExportModpack == nil {
				return errActionUnavailable
			}
			return s.Commands.ExportModpack(ctx, name, dest)
		}, nil)
		return nil
	})
}
