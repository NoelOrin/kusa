package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// MetaFileName 是每个实例目录下保存 kusa 实例覆盖配置的文件名。
// 实例自身的版本清单是 <实例名>.json，与该文件分离。
const MetaFileName = "instance.json"

// Manager 管理实例：实例即 gameRoot/versions/<实例名> 目录。
//
// 目录下的 <实例名>.json 是版本清单，instance.json 只保存 kusa 的实例覆盖配置；
// 没有 instance.json 的外部安装版本同样作为实例列出并可启动。GameRoot 是共享
// 游戏根目录（包含 versions/libraries/assets），删除实例绝不触碰它本身。
type Manager struct {
	// GameRoot 是共享游戏根目录（.minecraft 等价目录）。
	GameRoot string
}

// NewManager 创建以 gameRoot 为游戏根目录的实例管理器。
func NewManager(gameRoot string) *Manager {
	return &Manager{GameRoot: gameRoot}
}

// VersionsRoot 返回实例（版本）所在的 versions 目录。
func (m *Manager) VersionsRoot() string {
	return filepath.Join(m.GameRoot, "versions")
}

// Get 读取指定实例；缺少 instance.json 时使用默认配置兜底。
func (m *Manager) Get(ctx context.Context, name string) (Instance, error) {
	if err := ctx.Err(); err != nil {
		return Instance{}, fmt.Errorf("instance: 读取实例已取消: %w", err)
	}
	dir, err := m.Dir(name)
	if err != nil {
		return Instance{}, err
	}
	if findVersionJSON(dir, name) == "" {
		return Instance{}, fmt.Errorf("instance: %w: %q 缺少版本清单", ErrNotFound, name)
	}
	return m.readLenientDir(dir, name)
}

// Save 写入已有实例目录下的 instance.json；尚无配置时创建默认时间戳。
func (m *Manager) Save(ctx context.Context, spec Instance) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("instance: 保存实例已取消: %w", err)
	}
	spec.VersionID = spec.Name
	if err := spec.Validate(); err != nil {
		return err
	}
	dir, err := m.Dir(spec.Name)
	if err != nil {
		return err
	}
	existing, err := m.readMeta(dir, spec.Name)
	switch {
	case err == nil:
		spec.CreatedAt = existing.CreatedAt
	case !os.IsNotExist(err):
		return err
	}
	now := time.Now()
	if spec.CreatedAt.IsZero() {
		spec.CreatedAt = now
	}
	if !now.After(spec.UpdatedAt) && !spec.UpdatedAt.IsZero() {
		now = spec.UpdatedAt.Add(time.Nanosecond)
	}
	spec.UpdatedAt = now
	return m.writeMeta(dir, spec)
}

// Delete 删除实例目录（versions/<name>），不触碰共享的 GameRoot。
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

// Trash 校验实例目录并通过 move 把它移到回收站。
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

// Rename 重命名实例：移动版本目录，并把 <old>.json/jar 改名为 <new>.*、同步 JSON id。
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
	toDir := filepath.Join(m.VersionsRoot(), to)
	caseOnly := strings.EqualFold(from, to)
	if _, statErr := os.Stat(toDir); statErr == nil && !caseOnly {
		return Instance{}, fmt.Errorf("%w: %q", ErrDuplicate, to)
	}

	inst, err := m.readLenientDir(fromDir, from)
	if err != nil {
		return Instance{}, err
	}
	if caseOnly {
		tmpDir := filepath.Join(m.VersionsRoot(), "."+to+".rename-tmp")
		defer os.RemoveAll(tmpDir)
		if err := os.Rename(fromDir, tmpDir); err != nil {
			return Instance{}, fmt.Errorf("instance: 重命名目录失败: %w", err)
		}
		if err := os.Rename(tmpDir, toDir); err != nil {
			return Instance{}, fmt.Errorf("instance: 重命名目录失败: %w", err)
		}
	} else if err := os.Rename(fromDir, toDir); err != nil {
		return Instance{}, fmt.Errorf("instance: 重命名目录失败: %w", err)
	}

	rollback := func(cause error) (Instance, error) {
		var errs []error
		if err := renameVersionIdentity(toDir, to, from); err != nil {
			errs = append(errs, err)
		}
		if caseOnly {
			tmpDir := filepath.Join(m.VersionsRoot(), "."+from+".rollback-tmp")
			if err := os.Rename(toDir, tmpDir); err != nil {
				errs = append(errs, err)
			} else if err := os.Rename(tmpDir, fromDir); err != nil {
				errs = append(errs, err)
			}
			_ = os.RemoveAll(tmpDir)
		} else if err := os.Rename(toDir, fromDir); err != nil {
			errs = append(errs, err)
		}
		return Instance{}, errors.Join(append([]error{cause}, errs...)...)
	}
	if err := renameVersionIdentity(toDir, from, to); err != nil {
		return rollback(err)
	}
	now := time.Now()
	inst.Name = to
	inst.VersionID = to
	inst.UpdatedAt = now
	if inst.CreatedAt.IsZero() {
		inst.CreatedAt = now
	}
	if err := m.writeMeta(toDir, inst); err != nil {
		return rollback(err)
	}
	return inst, nil
}

// UpdateCategory 把全部实例的 Category 从 from 改为 to；to 为空表示取消分类。
// 用于分类注册表重命名或删除时保持 instance.json 中的归属一致。
func (m *Manager) UpdateCategory(ctx context.Context, from, to string) error {
	if from == "" {
		return nil
	}
	insts, err := m.List(ctx)
	if err != nil {
		return err
	}
	type updated struct {
		inst     Instance
		previous string
	}
	var done []updated
	for _, inst := range insts {
		if inst.Category != from {
			continue
		}
		previous := inst.Category
		inst.Category = to
		if err := m.Save(ctx, inst); err != nil {
			var errs []error
			errs = append(errs, err)
			for i := len(done) - 1; i >= 0; i-- {
				revert := done[i].inst
				revert.Category = done[i].previous
				if revertErr := m.Save(ctx, revert); revertErr != nil {
					errs = append(errs, revertErr)
				}
			}
			return errors.Join(errs...)
		}
		done = append(done, updated{inst: inst, previous: previous})
	}
	return nil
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
	return LayoutFor(m.GameRoot, dir, inst.Isolated), nil
}

// Dir 返回指定实例的版本目录（versions/<name>）。
func (m *Manager) Dir(name string) (string, error) {
	if err := validateName(name); err != nil {
		return "", err
	}
	dir := filepath.Join(m.VersionsRoot(), name)
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("instance: %w: %q", ErrNotFound, name)
		}
		return "", fmt.Errorf("instance: 检查 %s 失败: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("instance: %w: %q 不是目录", ErrNotFound, name)
	}
	return dir, nil
}

// Reserve 在 versions 下预占同名实例目录，返回目录路径与失败回滚函数。
// 目录预占与重名校验的唯一入口；调用方负责写入版本清单与元数据，失败时调用 rollback。
func (m *Manager) Reserve(ctx context.Context, name string) (string, func() error, error) {
	if err := ctx.Err(); err != nil {
		return "", nil, fmt.Errorf("instance: 预占实例已取消: %w", err)
	}
	if err := validateName(name); err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(m.VersionsRoot(), 0o755); err != nil {
		return "", nil, fmt.Errorf("instance: 创建 versions 目录失败: %w", err)
	}
	dir := filepath.Join(m.VersionsRoot(), name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		if os.IsExist(err) {
			return "", nil, fmt.Errorf("%w: %q", ErrDuplicate, name)
		}
		return "", nil, fmt.Errorf("instance: 创建实例目录失败: %w", err)
	}
	return dir, func() error { return os.RemoveAll(dir) }, nil
}

// Create 在 versions 下创建实例，并把 baseVersionID 的版本清单（及本地 jar）落到实例目录。
//
// 若基准版本清单本地缺失，则生成 inheritsFrom 指向基准版本的清单；成功后实例的
// VersionID 与 Name 一致（版本即实例）。
func (m *Manager) Create(ctx context.Context, spec Instance) (Instance, error) {
	if err := ctx.Err(); err != nil {
		return Instance{}, fmt.Errorf("instance: 创建实例已取消: %w", err)
	}
	baseID := strings.TrimSpace(spec.VersionID)
	if err := spec.Validate(); err != nil {
		return Instance{}, err
	}
	dir, rollback, err := m.Reserve(ctx, spec.Name)
	if err != nil {
		return Instance{}, err
	}
	cleanup := func(cause error) (Instance, error) {
		_ = rollback()
		return Instance{}, cause
	}

	baseDir := filepath.Join(m.VersionsRoot(), baseID)
	baseJSON := findVersionJSON(baseDir, baseID)
	if baseJSON != "" {
		raw, err := os.ReadFile(baseJSON)
		if err != nil {
			return cleanup(err)
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			return cleanup(fmt.Errorf("instance: 解析基准版本清单失败: %w", err))
		}
		setJSONString(obj, "id", spec.Name)
		if _, ok := obj["gameVersion"]; !ok {
			if _, inherits := obj["inheritsFrom"]; !inherits {
				setJSONString(obj, "gameVersion", baseID)
			}
		}
		out, err := json.MarshalIndent(obj, "", "  ")
		if err != nil {
			return cleanup(err)
		}
		if err := os.WriteFile(filepath.Join(dir, spec.Name+".json"), out, 0o644); err != nil {
			return cleanup(err)
		}
	} else {
		obj := map[string]json.RawMessage{}
		setJSONString(obj, "id", spec.Name)
		if baseID != spec.Name {
			setJSONString(obj, "inheritsFrom", baseID)
		}
		out, _ := json.MarshalIndent(obj, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, spec.Name+".json"), out, 0o644); err != nil {
			return cleanup(err)
		}
	}
	// 本地基准 jar 存在时一并复制为 <实例名>.jar，保证实例自包含。
	if baseJar := findClientJar(baseDir, baseID, baseJSON); baseJar != "" {
		if err := copyTreeFile(filepath.Join(dir, spec.Name+".jar"), baseJar); err != nil {
			return cleanup(err)
		}
	}

	now := time.Now()
	spec.VersionID = spec.Name
	spec.CreatedAt = now
	spec.UpdatedAt = now
	if spec.Isolated {
		if err := EnsureLayout(LayoutFor(m.GameRoot, dir, true)); err != nil {
			return cleanup(err)
		}
	}
	if err := m.writeMeta(dir, spec); err != nil {
		return cleanup(err)
	}
	return spec, nil
}

// List 列出 versions 下所有具备版本清单的目录实例，按名称排序。
func (m *Manager) List(ctx context.Context) ([]Instance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("instance: 列出实例已取消: %w", err)
	}
	entries, err := os.ReadDir(m.VersionsRoot())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("instance: 读取 versions 目录失败: %w", err)
	}
	out := make([]Instance, 0, len(entries))
	var problems []error
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(m.VersionsRoot(), entry.Name())
		if findVersionJSON(dir, entry.Name()) == "" {
			continue
		}
		inst, readErr := m.readLenientDir(dir, entry.Name())
		if readErr != nil {
			problems = append(problems, fmt.Errorf("%q: %w", entry.Name(), readErr))
			continue
		}
		out = append(out, inst)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, errors.Join(problems...)
}

func (m *Manager) readMeta(dir, name string) (Instance, error) {
	path := filepath.Join(dir, MetaFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return Instance{}, err
	}
	var inst Instance
	if err := json.Unmarshal(data, &inst); err != nil {
		return Instance{}, fmt.Errorf("instance: %w: 解析 %s 失败: %w", ErrCorruptMetadata, path, err)
	}
	inst.Name = name
	inst.VersionID = name
	return inst, nil
}

func (m *Manager) readLenientDir(dir, name string) (Instance, error) {
	inst, err := m.readMeta(dir, name)
	if err != nil {
		if os.IsNotExist(err) {
			return Instance{Name: name, VersionID: name, Isolated: true}, nil
		}
		return Instance{}, err
	}
	return inst, nil
}

// writeMeta 原子写入 instance.json（临时文件 + rename）。
func (m *Manager) writeMeta(dir string, inst Instance) error {
	inst.Name = strings.TrimSpace(inst.Name)
	inst.VersionID = inst.Name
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
	if err := os.Rename(tmpName, filepath.Join(dir, MetaFileName)); err != nil {
		cleanup()
		return fmt.Errorf("instance: 提交 %s 失败: %w", MetaFileName, err)
	}
	return nil
}

func setJSONString(obj map[string]json.RawMessage, key, value string) {
	raw, _ := json.Marshal(value)
	obj[key] = raw
}

// findVersionJSON 返回实例版本清单路径：优先 <name>.json，兼容目录内唯一的其他 json。
func findVersionJSON(dir, name string) string {
	candidate := filepath.Join(dir, name+".json")
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var found string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || e.Name() == MetaFileName {
			continue
		}
		if found != "" {
			return ""
		}
		found = filepath.Join(dir, e.Name())
	}
	return found
}

func findClientJar(dir, name, jsonPath string) string {
	candidates := []string{filepath.Join(dir, name+".jar")}
	if jsonPath != "" {
		candidates = append(candidates, filepath.Join(dir, strings.TrimSuffix(filepath.Base(jsonPath), ".json")+".jar"))
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// renameVersionIdentity 把目录内版本清单与 jar 重命名为 <newName>.* 并改写 JSON id。
func renameVersionIdentity(dir, oldName, newName string) error {
	oldJSON := findVersionJSON(dir, oldName)
	obj := map[string]json.RawMessage{}
	if oldJSON != "" {
		raw, err := os.ReadFile(oldJSON)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &obj); err != nil {
			return fmt.Errorf("instance: 解析版本清单失败: %w", err)
		}
	}
	setJSONString(obj, "id", newName)
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return err
	}
	newJSON := filepath.Join(dir, newName+".json")
	if err := os.WriteFile(newJSON, out, 0o644); err != nil {
		return err
	}
	if oldJSON != "" && !sameFile(oldJSON, newJSON) {
		_ = os.Remove(oldJSON)
	}
	newJar := filepath.Join(dir, newName+".jar")
	var stems []string
	if oldName != "" {
		stems = append(stems, oldName)
	}
	if oldJSON != "" {
		stems = append(stems, strings.TrimSuffix(filepath.Base(oldJSON), ".json"))
	}
	for _, stem := range stems {
		oldJar := filepath.Join(dir, stem+".jar")
		if filepath.Clean(oldJar) == filepath.Clean(newJar) {
			continue
		}
		if info, err := os.Stat(oldJar); err == nil && !info.IsDir() {
			if err := os.Rename(oldJar, newJar); err != nil {
				return fmt.Errorf("instance: 重命名 jar 失败: %w", err)
			}
			break
		}
	}
	return nil
}

// sameFile 判断两个路径是否指向同一文件；大小写不敏感文件系统上大小写重命名会命中同一文件。
func sameFile(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(ai, bi)
}
