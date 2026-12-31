package store

import (
	"context"
	"encoding/json"
	"fmt"
)

// currentSchemaVersion 是 state.db 当前文档版本。
const currentSchemaVersion = 2

// Migrate 加载并按需升级 schema；重复调用幂等。
// 状态损坏时先保留 .bak 备份再返回错误，不覆写原始数据。
func (s *Store) Migrate(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkOpen(ctx); err != nil {
		return err
	}

	data, err := s.backend.Read(ctx)
	if err != nil {
		return fmt.Errorf("store: 读取状态失败: %w", err)
	}
	if len(data) == 0 {
		return s.saveLocked(ctx, dbState{SchemaVersion: currentSchemaVersion})
	}

	var st dbState
	if err := json.Unmarshal(data, &st); err != nil {
		if bakErr := s.backend.Backup(ctx, data); bakErr != nil {
			return fmt.Errorf("store: 解析状态失败并备份失败: %w / %w", err, bakErr)
		}
		return fmt.Errorf("store: 解析状态失败: %w", err)
	}
	if st.SchemaVersion > currentSchemaVersion {
		return fmt.Errorf("store: schema 版本 %d 高于当前程序支持的 %d，请升级 kusa", st.SchemaVersion, currentSchemaVersion)
	}
	if st.SchemaVersion == currentSchemaVersion {
		s.state = st
		return nil
	}
	if st.SchemaVersion < 2 {
		// 版本 1 → 2：实例分类归属与实例收藏迁往各实例目录的 instance.json，由 app 启动时消费。
		var legacy struct {
			InstanceCategories map[string]int64 `json:"instanceCategories"`
			Favorites          []Favorite       `json:"favorites"`
		}
		if err := json.Unmarshal(data, &legacy); err == nil {
			s.legacyCategories = legacy.InstanceCategories
			kept := make([]Favorite, 0, len(st.Favorites))
			for _, f := range legacy.Favorites {
				if f.Kind == "instance" {
					s.legacyFavorites = append(s.legacyFavorites, f)
					continue
				}
				kept = append(kept, f)
			}
			st.Favorites = kept
		}
	}

	// 版本 0 → 1：补齐 ID 计数器，避免与已有记录 ID 冲突。
	if st.SchemaVersion < 1 {
		for _, c := range st.Categories {
			if c.ID > st.NextID {
				st.NextID = c.ID
			}
		}
		for _, r := range st.Servers {
			if r.ID > st.NextID {
				st.NextID = r.ID
			}
		}
		for _, a := range st.Accounts {
			if a.ID > st.NextID {
				st.NextID = a.ID
			}
		}
	}
	st.SchemaVersion = currentSchemaVersion
	return s.saveLocked(ctx, st)
}
