package instance

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MetaFileName 是每个实例目录下保存自身配置的文件名。
const MetaFileName = "instance.json"

// Store 是实例目录的便捷门面，Root 即实例根目录。
//
// CRUD 委托给 Manager，保证 instance.json 始终只有一条写入路径；
// List 保留对缺少 instance.json 的手工目录的宽松可见性。
type Store struct {
	// Root 是实例根目录。
	Root string
}

func (s Store) manager() *Manager {
	return NewManager(s.Root, filepath.Dir(s.Root))
}

// List 读取全部实例，按名称排序。
//
// 没有 instance.json 的目录也列出来（用目录名兜底）：用户手动放的
// 游戏目录应当可见，而不是凭空消失。损坏的 instance.json 收集到返回错误。
func (s Store) List() ([]Instance, error) {
	entries, err := os.ReadDir(s.Root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("instance: 读取 %s 失败: %w", s.Root, err)
	}

	out := make([]Instance, 0, len(entries))
	var problems []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if sharedDirNames[e.Name()] {
			continue
		}
		inst, err := s.readLenient(e.Name())
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		out = append(out, inst)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	if len(problems) > 0 {
		return out, fmt.Errorf("instance: %d 个实例配置有问题:\n%s", len(problems), strings.Join(problems, "\n"))
	}
	return out, nil
}

func (s Store) readLenient(name string) (Instance, error) {
	path := filepath.Join(s.Root, name, MetaFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Instance{Name: name, Isolated: true}, nil
		}
		return Instance{}, fmt.Errorf("instance: 读取 %s 失败: %w", path, err)
	}
	var inst Instance
	if err := json.Unmarshal(data, &inst); err != nil {
		return Instance{}, fmt.Errorf("instance: 解析 %s 失败: %w", path, err)
	}
	inst.Name = name
	return inst, nil
}

// Get 读取指定实例。
func (s Store) Get(name string) (Instance, error) {
	return s.manager().Get(context.Background(), name)
}

// Create 创建实例并建好目录布局。
func (s Store) Create(inst Instance) error {
	_, err := s.manager().Create(context.Background(), inst)
	return err
}

// Save 更新已有实例的配置。
func (s Store) Save(inst Instance) error {
	return s.manager().Save(context.Background(), inst)
}

// Rename 重命名实例，连同目录一起移动。
func (s Store) Rename(oldName, newName string) error {
	_, err := s.manager().Rename(context.Background(), oldName, newName)
	return err
}

// Delete 删除实例目录。
//
// 这是不可恢复的破坏性操作，调用方必须自行向用户确认。
func (s Store) Delete(name string) error {
	return s.manager().Delete(context.Background(), name)
}
