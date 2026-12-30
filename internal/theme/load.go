package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DirName 是用户主题目录名，位于数据目录下。
const DirName = "themes"

// Extension 是主题文件的扩展名。
const Extension = ".json"

// Loader 从目录加载用户主题。
//
// 目录不存在时返回空集合而不是错误：没装过自定义主题是正常状态。
type Loader struct {
	// Dir 是主题目录。
	Dir string
}

// Load 读取目录下全部主题文件，按名返回。
//
// 单个文件损坏不会拖垮整体：坏文件被收集到返回的错误里，
// 其余主题照常可用——用户写错一个主题不该导致所有主题消失。
func (l Loader) Load() (map[string]Theme, error) {
	entries, err := os.ReadDir(l.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]Theme{}, nil
		}
		return nil, fmt.Errorf("theme: 读取主题目录 %s 失败: %w", l.Dir, err)
	}

	// 排序保证错误信息顺序稳定。
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	out := make(map[string]Theme, len(entries))
	var problems []string

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), Extension) {
			continue
		}
		path := filepath.Join(l.Dir, entry.Name())

		theme, err := ReadFile(path)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		if _, dup := out[theme.Name]; dup {
			problems = append(problems, fmt.Sprintf("theme: %s 的主题名 %q 与已有主题重复", path, theme.Name))
			continue
		}
		out[theme.Name] = theme
	}

	if len(problems) > 0 {
		return out, fmt.Errorf("theme: %d 个主题文件有问题:\n%s", len(problems), strings.Join(problems, "\n"))
	}
	return out, nil
}

// ReadFile 读取并校验单个主题文件。
func ReadFile(path string) (Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, fmt.Errorf("theme: 读取 %s 失败: %w", path, err)
	}

	var t Theme
	// DisallowUnknownFields 让拼错的字段立刻报错，而不是被静默忽略。
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return Theme{}, fmt.Errorf("theme: 解析 %s 失败: %w", path, err)
	}

	if err := t.Validate(); err != nil {
		return Theme{}, fmt.Errorf("theme: %s 校验失败: %w", path, err)
	}
	return t.Normalize(), nil
}

// Save 把主题写入目录，文件名取主题名。
//
// 写入用临时文件再改名，避免写到一半留下坏文件。
func Save(dir string, t Theme) (string, error) {
	if err := t.Validate(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("theme: 创建目录 %s 失败: %w", dir, err)
	}

	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return "", fmt.Errorf("theme: 序列化主题失败: %w", err)
	}

	path := filepath.Join(dir, t.Name+Extension)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", fmt.Errorf("theme: 写入 %s 失败: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("theme: 重命名 %s 失败: %w", path, err)
	}
	return path, nil
}

// Remove 删除目录中主题名为 name 的主题文件，返回是否有文件被删除。
//
// 按文件内声明的 name 匹配而不是直接拼文件名：
// 手写的主题文件可能与主题名不同名，仍然能从这里删掉。
func Remove(dir, name string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("theme: 读取主题目录 %s 失败: %w", dir, err)
	}

	removed := false
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), Extension) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		t, err := ReadFile(path)
		if err != nil || t.Name != name {
			continue
		}
		if err := os.Remove(path); err != nil {
			return removed, fmt.Errorf("theme: 删除 %s 失败: %w", path, err)
		}
		removed = true
	}
	return removed, nil
}
