package modpack

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// stateFileName 是实例目录内记录安装进度的文件名。
const stateFileName = ".modpack-state.json"

// packState 是 .modpack-state.json 的磁盘格式。
type packState struct {
	Identity  string   `json:"identity"`
	Completed []string `json:"completed"`
}

// manifestIdentity 计算清单的稳定指纹，用于判断格式或清单是否变化。
func manifestIdentity(m Manifest) string {
	data, _ := json.Marshal(m)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// readState 读取断点状态；文件不存在时返回零值状态。
func readState(instanceDir string) (packState, error) {
	path := filepath.Join(instanceDir, stateFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return packState{}, nil
		}
		return packState{}, fmt.Errorf("%w: 读取断点状态失败: %v", ErrInvalidPack, err)
	}
	var st packState
	if err := json.Unmarshal(data, &st); err != nil {
		return packState{}, fmt.Errorf("%w: 解析断点状态失败: %v", ErrInvalidPack, err)
	}
	return st, nil
}

// writeState 原子写入断点状态文件。
func writeState(instanceDir string, st packState) error {
	if err := os.MkdirAll(instanceDir, 0o755); err != nil {
		return fmt.Errorf("modpack: 创建实例目录失败: %w", err)
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("modpack: 编码断点状态失败: %w", err)
	}
	path := filepath.Join(instanceDir, stateFileName)
	tmp, err := os.CreateTemp(instanceDir, ".modpack-state-*")
	if err != nil {
		return fmt.Errorf("modpack: 创建断点状态临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return fmt.Errorf("modpack: 写入断点状态失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("modpack: 关闭断点状态文件失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("modpack: 提交断点状态失败: %w", err)
	}
	return nil
}

// isCompleted 判断某个已完成键是否在列表中。
func (st packState) isCompleted(key string) bool {
	for _, k := range st.Completed {
		if k == key {
			return true
		}
	}
	return false
}

// markCompleted 追加一个已完成键（幂等）。
func (st *packState) markCompleted(key string) {
	if !st.isCompleted(key) {
		st.Completed = append(st.Completed, key)
	}
}

// verifyFile 校验已存在文件的大小与 SHA-1 是否匹配期望值。
func verifyFile(path, sha1Hex string, size int64) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if size > 0 && info.Size() != size {
		return false
	}
	if sha1Hex == "" {
		return true
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), sha1Hex)
}
