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

// locationsFile 记录额外实例文件夹，存放在默认实例根目录下。
const locationsFile = ".locations.json"

// normalizeLocation 校验并规范化实例文件夹路径。
func normalizeLocation(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", fmt.Errorf("instance: 实例文件夹不能为空")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("instance: 解析实例文件夹 %q 失败: %w", dir, err)
	}
	return filepath.Clean(abs), nil
}

// defaultRoot 返回默认实例根目录的规范化路径。
func (m *Manager) defaultRoot() string {
	root, err := normalizeLocation(m.InstancesRoot)
	if err != nil {
		return filepath.Clean(m.InstancesRoot)
	}
	return root
}

// readExtraRoots 读取已登记的额外实例文件夹。
func (m *Manager) readExtraRoots() ([]string, error) {
	path := filepath.Join(m.defaultRoot(), locationsFile)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("instance: 读取实例文件夹登记失败: %w", err)
	}
	var raw []string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("instance: 解析实例文件夹登记失败: %w", err)
	}
	defaultRoot := m.defaultRoot()
	seen := map[string]bool{defaultRoot: true}
	out := make([]string, 0, len(raw))
	for _, dir := range raw {
		clean, normErr := normalizeLocation(dir)
		if normErr != nil || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	return out, nil
}

// writeExtraRoots 原子写入额外实例文件夹登记。
func (m *Manager) writeExtraRoots(roots []string) error {
	root := m.defaultRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return fmt.Errorf("instance: 创建默认实例根目录失败: %w", err)
	}
	data, err := json.MarshalIndent(roots, "", "  ")
	if err != nil {
		return fmt.Errorf("instance: 序列化实例文件夹登记失败: %w", err)
	}
	path := filepath.Join(root, locationsFile)
	tmp, err := os.CreateTemp(root, ".locations-*.tmp")
	if err != nil {
		return fmt.Errorf("instance: 创建实例文件夹登记临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("instance: 写入实例文件夹登记失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("instance: 关闭实例文件夹登记失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("instance: 提交实例文件夹登记失败: %w", err)
	}
	return nil
}

// Roots 返回默认实例根与所有已登记的额外实例文件夹，默认根排在最前。
func (m *Manager) Roots() ([]string, error) {
	extras, err := m.readExtraRoots()
	if err != nil {
		return nil, err
	}
	return append([]string{m.defaultRoot()}, extras...), nil
}

// AddRoot 登记一个存放实例目录的文件夹；目录不存在时创建。
func (m *Manager) AddRoot(dir string) error {
	clean, err := normalizeLocation(dir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(clean, MetaFileName)); err == nil {
		return fmt.Errorf("instance: 文件夹 %q 本身是实例目录，请选择它的上级文件夹", clean)
	}
	info, statErr := os.Stat(clean)
	if statErr == nil && !info.IsDir() {
		return fmt.Errorf("instance: %s 不是文件夹", clean)
	}
	if statErr != nil && !os.IsNotExist(statErr) {
		return fmt.Errorf("instance: 检查实例文件夹 %s 失败: %w", clean, statErr)
	}
	if os.IsNotExist(statErr) {
		if err := os.MkdirAll(clean, 0o755); err != nil {
			return fmt.Errorf("instance: 创建实例文件夹 %s 失败: %w", clean, err)
		}
	}
	if clean == m.defaultRoot() {
		return nil
	}
	extras, err := m.readExtraRoots()
	if err != nil {
		return err
	}
	for _, existing := range extras {
		if existing == clean {
			return nil
		}
	}
	return m.writeExtraRoots(append(extras, clean))
}

// Dir 返回指定实例的真实目录；在默认根与额外实例文件夹中按登记顺序查找。
func (m *Manager) Dir(name string) (string, error) {
	if err := validateName(name); err != nil {
		return "", err
	}
	roots, err := m.Roots()
	if err != nil {
		return "", err
	}
	for _, root := range roots {
		dir := filepath.Join(root, name)
		info, statErr := os.Stat(dir)
		if statErr == nil {
			if !info.IsDir() {
				return "", fmt.Errorf("instance: %w: %q 不是目录", ErrNotFound, name)
			}
			return dir, nil
		}
		if !os.IsNotExist(statErr) {
			return "", fmt.Errorf("instance: 检查 %s 失败: %w", dir, statErr)
		}
	}
	return "", fmt.Errorf("instance: %w: %q", ErrNotFound, name)
}

// hasDuplicatedName 检查任意已登记文件夹（以及 extraRoot）下是否已有同名目录。
func (m *Manager) hasDuplicatedName(name, extraRoot string) (bool, error) {
	roots, err := m.Roots()
	if err != nil {
		return false, err
	}
	if extraRoot != "" && !containsRoot(roots, extraRoot) {
		roots = append(roots, extraRoot)
	}
	for _, root := range roots {
		dir := filepath.Join(root, name)
		_, statErr := os.Stat(dir)
		if statErr == nil {
			return true, nil
		}
		if !os.IsNotExist(statErr) {
			return false, fmt.Errorf("instance: 检查 %s 失败: %w", dir, statErr)
		}
	}
	return false, nil
}

// containsRoot 判断文件夹列表中是否已包含目标路径。
func containsRoot(roots []string, target string) bool {
	for _, root := range roots {
		if root == target {
			return true
		}
	}
	return false
}

// CreateAt 在指定文件夹下创建实例；location 为空时使用默认实例根，成功后自动登记该文件夹。
func (m *Manager) CreateAt(ctx context.Context, spec Instance, location string) (Instance, error) {
	if err := ctx.Err(); err != nil {
		return Instance{}, fmt.Errorf("instance: 创建实例已取消: %w", err)
	}
	if err := spec.Validate(); err != nil {
		return Instance{}, err
	}
	root := m.defaultRoot()
	if strings.TrimSpace(location) != "" {
		clean, err := normalizeLocation(location)
		if err != nil {
			return Instance{}, err
		}
		root = clean
	}
	if _, err := os.Stat(filepath.Join(root, MetaFileName)); err == nil {
		return Instance{}, fmt.Errorf("instance: 所选位置 %q 本身是实例目录，请选择它的上级文件夹", root)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Instance{}, fmt.Errorf("instance: 创建实例文件夹 %s 失败: %w", root, err)
	}
	duplicated, err := m.hasDuplicatedName(spec.Name, root)
	if err != nil {
		return Instance{}, err
	}
	if duplicated {
		return Instance{}, fmt.Errorf("instance: %w: %q", ErrDuplicate, spec.Name)
	}
	dir := filepath.Join(root, spec.Name)
	if _, err := os.Stat(dir); err == nil {
		return Instance{}, fmt.Errorf("instance: %w: %q", ErrDuplicate, spec.Name)
	} else if !os.IsNotExist(err) {
		return Instance{}, fmt.Errorf("instance: 检查实例目录 %s 失败: %w", dir, err)
	}
	now := time.Now()
	if spec.CreatedAt.IsZero() {
		spec.CreatedAt = now
	}
	spec.UpdatedAt = now
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Instance{}, fmt.Errorf("instance: 创建实例目录失败: %w", err)
	}
	if err := EnsureLayout(LayoutFor(dir, spec)); err != nil {
		os.RemoveAll(dir)
		return Instance{}, err
	}
	if err := m.writeMeta(dir, spec); err != nil {
		os.RemoveAll(dir)
		return Instance{}, err
	}
	if err := m.AddRoot(root); err != nil {
		os.RemoveAll(dir)
		return Instance{}, fmt.Errorf("instance: 登记实例文件夹失败: %w", err)
	}
	return spec, nil
}

// List 宽松列出全部实例文件夹下的目录（缺少 instance.json 时用目录名兜底），按名称排序。
func (m *Manager) List(ctx context.Context) ([]Instance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("instance: 列出实例已取消: %w", err)
	}
	roots, err := m.Roots()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Instance
	var problems []string
	for _, root := range roots {
		entries, readErr := os.ReadDir(root)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue
			}
			problems = append(problems, fmt.Sprintf("instance: 读取 %s 失败: %v", root, readErr))
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || sharedDirNames[entry.Name()] || seen[entry.Name()] {
				continue
			}
			name := entry.Name()
			inst, metaErr := m.readLenientDir(filepath.Join(root, name), name)
			if metaErr != nil {
				problems = append(problems, metaErr.Error())
				continue
			}
			seen[name] = true
			out = append(out, inst)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	if len(problems) > 0 {
		return out, errors.Join(stringsErr(problems))
	}
	return out, nil
}

// stringsErr 把字符串问题合并为 error。
func stringsErr(problems []string) error {
	errs := make([]error, 0, len(problems))
	for _, problem := range problems {
		errs = append(errs, errors.New(problem))
	}
	return errors.Join(errs...)
}

// readLenientDir 读取实例目录元数据；缺少 instance.json 时返回默认隔离实例。
func (m *Manager) readLenientDir(dir, name string) (Instance, error) {
	path := filepath.Join(dir, MetaFileName)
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
