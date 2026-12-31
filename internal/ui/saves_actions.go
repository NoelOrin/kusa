package ui

import (
	"context"
	"strings"
)

// loadSaves 加载当前实例存档列表。
func (s *State) loadSaves() {
	if s.Commands.ListSaves == nil {
		return
	}
	name := s.SelectedInstance
	if name == "" || (s.savesLoaded && s.savesFor == name) || s.savesLoading {
		return
	}
	s.savesLoading = true
	var saves []SaveView
	s.spawn(func(ctx context.Context) error {
		var err error
		saves, err = s.Commands.ListSaves(ctx, name)
		return err
	}, func(err error) {
		s.savesLoading = false
		s.savesFor = name
		s.savesLoaded = true
		if err != nil {
			s.Saves = nil
			return
		}
		s.Saves = saves
	})
}

// importSave 选择存档文件并异步导入当前实例。
func (s *State) importSave() {
	name := s.SelectedInstance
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
			if s.Commands.ImportSave == nil {
				return errActionUnavailable
			}
			return s.Commands.ImportSave(ctx, name, path)
		}, func(err error) {
			if err == nil {
				s.savesLoaded = false
				s.loadSaves()
			}
		})
		return nil
	})
}

// beginSaveEdit 进入存档重命名或复制的输入态。
func (s *State) beginSaveEdit(save SaveView, mode string) {
	s.SaveEditingID = save.ID
	s.SaveEditMode = mode
	if mode == "copy" {
		s.SaveEditName = save.ID + "-副本"
		return
	}
	s.SaveEditName = save.ID
}

// cancelSaveEdit 退出存档编辑态。
func (s *State) cancelSaveEdit() {
	s.SaveEditingID = ""
	s.SaveEditMode = ""
	s.SaveEditName = ""
}

// commitSaveEdit 提交重命名或复制，成功后重新加载存档列表。
func (s *State) commitSaveEdit(id string) {
	name := s.SelectedInstance
	newName := strings.TrimSpace(s.SaveEditName)
	if name == "" || newName == "" {
		return
	}
	mode := s.SaveEditMode
	s.spawn(func(ctx context.Context) error {
		if mode == "rename" {
			if s.Commands.RenameSave == nil {
				return errActionUnavailable
			}
			return s.Commands.RenameSave(ctx, name, id, newName)
		}
		if s.Commands.CopySave == nil {
			return errActionUnavailable
		}
		return s.Commands.CopySave(ctx, name, id, newName)
	}, func(err error) {
		if err != nil {
			return
		}
		s.cancelSaveEdit()
		s.savesLoaded = false
		s.loadSaves()
	})
}

// toggleSaveDatapacks 展开或收起指定存档的数据包列表。
func (s *State) toggleSaveDatapacks(save SaveView) {
	if s.SaveDatapacksFor == save.ID {
		s.SaveDatapacksFor = ""
		s.SaveDatapacks = nil
		return
	}
	s.SaveDatapacksFor = save.ID
	s.SaveDatapacks = nil
	s.loadSaveDatapacks(save.ID)
}

// loadSaveDatapacks 加载指定存档的数据包列表。
func (s *State) loadSaveDatapacks(id string) {
	name := s.SelectedInstance
	if name == "" || s.Commands.ListSaveDatapacks == nil || s.saveDatapacksLoad {
		return
	}
	s.saveDatapacksLoad = true
	var items []SaveDatapackView
	s.spawn(func(ctx context.Context) error {
		v, err := s.Commands.ListSaveDatapacks(ctx, name, id)
		items = v
		return err
	}, func(err error) {
		s.saveDatapacksLoad = false
		if err == nil && s.SaveDatapacksFor == id {
			s.SaveDatapacks = items
		}
	})
}

// importSaveDatapack 选择文件或目录并导入为指定存档的数据包。
func (s *State) importSaveDatapack(saveID string) {
	name := s.SelectedInstance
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
			if s.Commands.ImportSaveDatapack == nil {
				return errActionUnavailable
			}
			return s.Commands.ImportSaveDatapack(ctx, name, saveID, path)
		}, func(err error) {
			if err == nil && s.SaveDatapacksFor == saveID {
				s.loadSaveDatapacks(saveID)
			}
		})
		return nil
	})
}

// deleteSaveDatapack 删除指定存档的数据包并更新列表。
func (s *State) deleteSaveDatapack(saveID, dpName string) {
	name := s.SelectedInstance
	if name == "" {
		return
	}
	s.spawn(func(ctx context.Context) error {
		if s.Commands.DeleteSaveDatapack == nil {
			return errActionUnavailable
		}
		return s.Commands.DeleteSaveDatapack(ctx, name, saveID, dpName)
	}, func(err error) {
		if err != nil || s.SaveDatapacksFor != saveID {
			return
		}
		kept := make([]SaveDatapackView, 0, len(s.SaveDatapacks))
		for _, d := range s.SaveDatapacks {
			if d.Name != dpName {
				kept = append(kept, d)
			}
		}
		s.SaveDatapacks = kept
	})
}
