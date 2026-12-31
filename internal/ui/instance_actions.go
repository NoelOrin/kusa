package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// saveInstanceSettings 保存当前实例设置草稿。
func (s *State) saveInstanceSettings() {
	v := s.InstanceSettingsDraft.View()
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SaveInstance == nil {
			return errActionUnavailable
		}
		if err := s.Commands.SaveInstance(ctx, v); err != nil {
			return err
		}
		s.instanceSettingsSeen = InstanceView{}
		s.instanceModsFor = ""
		return nil
	})
}

// renameInstance 按 NewName 重命名当前实例。
func (s *State) renameInstance() {
	from := s.InstanceSettingsDraft.Name
	to := strings.TrimSpace(s.InstanceSettingsDraft.NewName)
	if to == "" || to == from {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.RenameInstance == nil {
			return errActionUnavailable
		}
		if err := s.Commands.RenameInstance(ctx, from, to); err != nil {
			return err
		}
		s.SelectedInstance = to
		s.InstanceSettingsDraft.Name = to
		s.InstanceSettingsDraft.NewName = to
		s.instanceSettingsSeen = InstanceView{}
		s.instanceModsFor = ""
		return nil
	})
}

// deleteInstance 删除当前实例并返回实例选择页。
func (s *State) deleteInstance() {
	s.deleteInstanceByName(s.InstanceSettingsDraft.Name, true)
}

// deleteInstanceByName 删除（优先回收站）指定实例并在成功后修正当前选中项。
func (s *State) deleteInstanceByName(name string, fromSettings bool) {
	if name == "" {
		return
	}
	var trash func(context.Context) error
	if s.Commands.TrashInstance != nil {
		trash = func(ctx context.Context) error { return s.Commands.TrashInstance(ctx, name) }
	}
	permanent := func(ctx context.Context) error {
		if s.Commands.DeleteInstance == nil {
			return errActionUnavailable
		}
		return s.Commands.DeleteInstance(ctx, name)
	}
	s.confirmTrash(name, trash, permanent, func() {
		found := false
		for _, v := range s.Instances {
			if v.Name == s.SelectedInstance {
				found = true
				break
			}
		}
		if !found {
			if len(s.Instances) > 0 {
				s.SelectedInstance = s.Instances[0].Name
			} else {
				s.SelectedInstance = ""
			}
		}
		s.instanceSettingsSeen = InstanceView{}
		s.instanceModsFor = ""
		if fromSettings {
			s.Back()
		}
	})
}

// exportInstance 选择导出路径并异步导出当前实例。
func (s *State) exportInstance() {
	s.exportInstanceByName(s.InstanceSettingsDraft.Name)
}

// exportInstanceByName 导出指定名称的实例。
func (s *State) exportInstanceByName(name string) {
	if name == "" {
		return
	}
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectSavePath == nil {
			return errActionUnavailable
		}
		dest, err := s.Commands.SelectSavePath(ctx, name+".zip")
		if err != nil || dest == "" {
			return err
		}
		s.spawn(func(ctx context.Context) error {
			if s.Commands.ExportInstance == nil {
				return errActionUnavailable
			}
			return s.Commands.ExportInstance(ctx, name, dest)
		}, nil)
		return nil
	})
}

// copyInstanceByName 复制指定实例到不冲突的新名称并选中副本。
func (s *State) copyInstanceByName(from string) {
	if from == "" {
		return
	}
	taken := map[string]bool{}
	for _, v := range s.Instances {
		taken[v.Name] = true
	}
	target := from + "-copy"
	for n := 2; taken[target]; n++ {
		target = fmt.Sprintf("%s-copy-%d", from, n)
	}
	if s.invoke(func(ctx context.Context) error {
		if s.Commands.CopyInstance == nil {
			return errActionUnavailable
		}
		return s.Commands.CopyInstance(ctx, from, target)
	}) {
		s.SelectedInstance = target
	}
}

// loadInstanceMods 加载当前实例的 mod 列表。
func (s *State) loadInstanceMods() {
	if s.Commands.GetInstanceMods == nil {
		return
	}
	name := s.InstanceSettingsDraft.Name
	if name == "" || s.instanceModsFor == name || s.instanceModsLoading {
		return
	}
	s.instanceModsLoading = true
	var mods []ModView
	s.spawn(func(ctx context.Context) error {
		var err error
		mods, err = s.Commands.GetInstanceMods(ctx, name)
		return err
	}, func(err error) {
		s.instanceModsLoading = false
		s.instanceModsFor = name
		if err != nil {
			s.InstanceMods = nil
			return
		}
		s.InstanceMods = mods
	})
}

// setModEnabled 切换 mod 启停并重新加载列表。
func (s *State) setModEnabled(mod ModView, enabled bool) {
	name := s.InstanceSettingsDraft.Name
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SetModEnabled == nil {
			return errActionUnavailable
		}
		if err := s.Commands.SetModEnabled(ctx, name, mod.FileName, enabled); err != nil {
			return err
		}
		s.instanceModsFor = ""
		s.loadInstanceMods()
		return nil
	})
}

// loadInstancePacks 加载当前实例的资源包与光影包列表。
func (s *State) loadInstancePacks() {
	if s.Commands.ListInstancePacks == nil {
		return
	}
	name := s.InstanceSettingsDraft.Name
	if name == "" || s.instancePacksFor == name || s.instancePacksLoading {
		return
	}
	s.instancePacksLoading = true
	var views map[string]PackListView
	s.spawn(func(ctx context.Context) error {
		views = make(map[string]PackListView, 3)
		for _, kind := range []string{"resourcepacks", "shaderpacks", "schematics"} {
			v, err := s.Commands.ListInstancePacks(ctx, name, kind)
			if err != nil {
				return err
			}
			views[kind] = v
		}
		return nil
	}, func(err error) {
		s.instancePacksLoading = false
		s.instancePacksFor = name
		if err != nil {
			s.InstancePacks = nil
			return
		}
		s.InstancePacks = views
	})
}

// importInstancePack 选择文件或文件夹并导入为资源包或光影包。
func (s *State) importInstancePack(kind string) {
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
			if s.Commands.ImportInstancePack == nil {
				return errActionUnavailable
			}
			return s.Commands.ImportInstancePack(ctx, name, kind, path)
		}, func(err error) {
			if err == nil {
				s.instancePacksFor = ""
				s.loadInstancePacks()
			}
		})
		return nil
	})
}

// deleteInstancePack 删除资源包或光影包并刷新列表。
func (s *State) deleteInstancePack(kind, item string) {
	name := s.InstanceSettingsDraft.Name
	if name == "" {
		return
	}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.DeleteInstancePack == nil {
			return errActionUnavailable
		}
		return s.Commands.DeleteInstancePack(ctx, name, kind, item)
	}, func(err error) {
		if err == nil {
			s.instancePacksFor = ""
			s.loadInstancePacks()
		}
	})
}

// loadInstanceScreenshots 加载当前实例的截图列表。
func (s *State) loadInstanceScreenshots() {
	if s.Commands.ListInstanceScreenshots == nil {
		return
	}
	name := s.InstanceSettingsDraft.Name
	if name == "" || s.instanceShotsFor == name || s.instanceShotsLoading {
		return
	}
	s.instanceShotsLoading = true
	var list ScreenshotListView
	s.spawn(func(ctx context.Context) error {
		var err error
		list, err = s.Commands.ListInstanceScreenshots(ctx, name)
		return err
	}, func(err error) {
		s.instanceShotsLoading = false
		s.instanceShotsFor = name
		if err != nil {
			s.InstanceShots = nil
			return
		}
		s.InstanceShots = list.Shots
		s.instanceShotsDir = list.Dir
	})
}

// selectInstanceScreenshot 打开某张截图的预览。
func (s *State) selectInstanceScreenshot(file string) {
	name := s.InstanceSettingsDraft.Name
	if name == "" || s.shotLoading == file {
		return
	}
	if s.ShotSelected == file && s.shotBitmap != nil {
		return
	}
	if s.Commands.ReadInstanceScreenshot == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	s.ShotSelected = file
	s.shotLoading = file
	var bm *ui.Bitmap
	s.spawn(func(ctx context.Context) error {
		data, err := s.Commands.ReadInstanceScreenshot(ctx, name, file)
		if err != nil {
			return err
		}
		decoded, derr := ui.DecodeBitmap(data)
		if derr != nil {
			return derr
		}
		bm = decoded
		return nil
	}, func(err error) {
		s.shotLoading = ""
		if err != nil {
			s.shotBitmap = nil
			return
		}
		s.shotBitmap = bm
	})
}

// deleteInstanceScreenshot 删除截图并刷新列表。
func (s *State) deleteInstanceScreenshot(file string) {
	name := s.InstanceSettingsDraft.Name
	if name == "" {
		return
	}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.DeleteInstanceScreenshot == nil {
			return errActionUnavailable
		}
		return s.Commands.DeleteInstanceScreenshot(ctx, name, file)
	}, func(err error) {
		if err != nil {
			return
		}
		if s.ShotSelected == file {
			s.ShotSelected = ""
			s.shotBitmap = nil
		}
		s.instanceShotsFor = ""
		s.loadInstanceScreenshots()
	})
}

// reinstallInstance 重装实例版本核心并更新加载器。
func (s *State) reinstallInstance() {
	name := s.InstanceSettingsDraft.Name
	if name == "" || s.reinstalling {
		return
	}
	if s.Commands.ReinstallInstance == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	s.reinstalling = true
	s.spawn(func(ctx context.Context) error {
		return s.Commands.ReinstallInstance(ctx, name)
	}, func(err error) {
		s.reinstalling = false
	})
}

// filteredInstanceMods 返回按 ModSearch 过滤后的 Mod 列表（匹配标题、文件名与元信息）。
func (s *State) filteredInstanceMods() []ModView {
	q := strings.ToLower(strings.TrimSpace(s.ModSearch))
	if q == "" {
		return s.InstanceMods
	}
	out := make([]ModView, 0, len(s.InstanceMods))
	for _, mod := range s.InstanceMods {
		title, meta := s.modTitleAndMeta(mod)
		hay := strings.ToLower(mod.FileName + " " + title + " " + meta + " " + mod.Err)
		if strings.Contains(hay, q) {
			out = append(out, mod)
		}
	}
	return out
}
