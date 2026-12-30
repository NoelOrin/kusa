package instance

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Manager 管理 instancesRoot 下的实例目录与 instance.json。
//
// 实例元数据只经本类型写入；目录名即实例名。GameRoot 是共享游戏资产根目录，
// 删除实例时绝不触碰它。
type Manager struct {
	// InstancesRoot 是实例根目录（通常是 <DataDir>/instances）。
	InstancesRoot string
	// GameRoot 是共享游戏资产根目录（版本库、资源等）。
	GameRoot string
}

// NewManager 创建实例管理器。
func NewManager(instancesRoot, gameRoot string) *Manager {
	return &Manager{InstancesRoot: instancesRoot, GameRoot: gameRoot}
}

// Create 校验实例、创建目录布局并原子写入 instance.json。
//
// 任一步失败都会删除新建的实例目录，不留半成品；同名实例已存在返回 ErrDuplicate。
func (m *Manager) Create(ctx context.Context, spec Instance) (Instance, error) {
	return m.CreateAt(ctx, spec, "")
}

// Get 读取指定实例的元数据。
func (m *Manager) Get(ctx context.Context, name string) (Instance, error) {
	if err := ctx.Err(); err != nil {
		return Instance{}, fmt.Errorf("instance: 读取实例已取消: %w", err)
	}
	if err := validateName(name); err != nil {
		return Instance{}, err
	}
	dir, err := m.Dir(name)
	if err != nil {
		return Instance{}, err
	}
	return m.readMeta(dir, name)
}

// Save 更新已有实例的元数据，保留 CreatedAt 并刷新 UpdatedAt。
func (m *Manager) Save(ctx context.Context, spec Instance) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("instance: 保存实例已取消: %w", err)
	}
	if err := spec.Validate(); err != nil {
		return err
	}

	dir, err := m.Dir(spec.Name)
	if err != nil {
		return err
	}
	existing, err := m.readMeta(dir, spec.Name)
	if err != nil {
		return err
	}

	spec.CreatedAt = existing.CreatedAt
	now := time.Now()
	if !now.After(existing.UpdatedAt) {
		now = existing.UpdatedAt.Add(time.Nanosecond)
	}
	spec.UpdatedAt = now
	return m.writeMeta(dir, spec)
}

// Delete 删除实例目录，不触碰共享的 GameRoot。
func (m *Manager) Delete(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("instance: 删除实例已取消: %w", err)
	}
	if err := validateName(name); err != nil {
		return err
	}
	dir, err := m.Dir(name)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("instance: 删除实例 %q 失败: %w", name, err)
	}
	return nil
}

// Trash 校验实例目录并通过 move 把它移到回收站，不触碰共享的 GameRoot。
func (m *Manager) Trash(ctx context.Context, name string, move func(context.Context, string) error) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("instance: 移入回收站已取消: %w", err)
	}
	if move == nil {
		return fmt.Errorf("instance: 缺少回收站实现")
	}
	if err := validateName(name); err != nil {
		return err
	}
	dir, err := m.Dir(name)
	if err != nil {
		return err
	}
	if err := move(ctx, dir); err != nil {
		return fmt.Errorf("instance: 移入回收站失败: %w", err)
	}
	return nil
}

// Rename 重命名实例：移动目录并改写元数据里的 Name。
//
// 目标已存在时返回 ErrDuplicate；元数据写入失败会回滚目录名。
func (m *Manager) Rename(ctx context.Context, from, to string) (Instance, error) {
	if err := ctx.Err(); err != nil {
		return Instance{}, fmt.Errorf("instance: 重命名实例已取消: %w", err)
	}
	if err := validateName(from); err != nil {
		return Instance{}, err
	}
	if err := validateName(to); err != nil {
		return Instance{}, err
	}
	if from == to {
		return m.Get(ctx, from)
	}

	fromDir, err := m.Dir(from)
	if err != nil {
		return Instance{}, err
	}
	toDir := filepath.Join(filepath.Dir(fromDir), to)
	duplicated, err := m.hasDuplicatedName(to, "")
	if err != nil {
		return Instance{}, err
	}
	if duplicated {
		return Instance{}, fmt.Errorf("instance: %w: %q", ErrDuplicate, to)
	}

	inst, err := m.readMeta(fromDir, from)
	if err != nil {
		return Instance{}, err
	}
	if err := os.Rename(fromDir, toDir); err != nil {
		return Instance{}, fmt.Errorf("instance: 重命名目录失败: %w", err)
	}

	inst.Name = to
	now := time.Now()
	if !now.After(inst.UpdatedAt) {
		now = inst.UpdatedAt.Add(time.Nanosecond)
	}
	inst.UpdatedAt = now
	if err := m.writeMeta(toDir, inst); err != nil {
		if rollbackErr := os.Rename(toDir, fromDir); rollbackErr != nil {
			return Instance{}, fmt.Errorf("%w；回滚目录失败: %v", err, rollbackErr)
		}
		return Instance{}, err
	}
	return inst, nil
}

// Layout 返回指定实例的目录布局。
func (m *Manager) Layout(name string) (Layout, error) {
	inst, err := m.Get(context.Background(), name)
	if err != nil {
		return Layout{}, err
	}
	dir, err := m.Dir(name)
	if err != nil {
		return Layout{}, err
	}
	return LayoutFor(dir, inst), nil
}

// readMeta 读取实例目录下的 instance.json。
func (m *Manager) readMeta(dir, name string) (Instance, error) {
	path := filepath.Join(dir, MetaFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Instance{}, fmt.Errorf("instance: %w: 实例 %q 缺少 %s", ErrCorruptMetadata, name, MetaFileName)
		}
		return Instance{}, fmt.Errorf("instance: 读取 %s 失败: %w", path, err)
	}
	var inst Instance
	if err := json.Unmarshal(data, &inst); err != nil {
		return Instance{}, fmt.Errorf("instance: %w: 解析 %s 失败: %w", ErrCorruptMetadata, path, err)
	}
	inst.Name = name
	return inst, nil
}

// writeMeta 原子写入 instance.json（临时文件 + rename）。
func (m *Manager) writeMeta(dir string, inst Instance) error {
	data, err := json.MarshalIndent(inst, "", "  ")
	if err != nil {
		return fmt.Errorf("instance: 序列化实例 %q 失败: %w", inst.Name, err)
	}
	tmp, err := os.CreateTemp(dir, MetaFileName+".*.tmp")
	if err != nil {
		return fmt.Errorf("instance: 创建临时元数据文件失败: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return fmt.Errorf("instance: 写入临时元数据失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return fmt.Errorf("instance: 关闭临时元数据失败: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		cleanup()
		return fmt.Errorf("instance: 设置元数据权限失败: %w", err)
	}
	path := filepath.Join(dir, MetaFileName)
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return fmt.Errorf("instance: 提交 %s 失败: %w", path, err)
	}
	return nil
}
