package install

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// BackupFolderName 是实例核心文件的备份目录名。
const BackupFolderName = "kusa-install-backups"

// Recovery 记录一次安装会话开始前的实例目录状态与本次创建的路径。
//
// 失败或取消时只回滚本次登记的路径与备份的核心文件，共享库与资源对象不受影响。
type Recovery struct {
	// InstanceDir 是规范化后的实例目录。
	InstanceDir string
	// InstanceName 是实例（版本）名称。
	InstanceName string
	// BackupsDir 是核心文件备份目录。
	BackupsDir string

	folderExisted bool
	backups       []string

	mu      sync.Mutex
	created []string
	seen    map[string]bool
	done    bool
}

// Begin 登记安装会话，并把已存在的 <name>.json、<name>.jar 备份到 BackupFolderName。
func Begin(instanceDir, instanceName string) (*Recovery, error) {
	if instanceDir == "" || instanceName == "" {
		return nil, fmt.Errorf("install: 恢复会话缺少实例目录或名称")
	}
	abs, err := filepath.Abs(instanceDir)
	if err != nil {
		return nil, fmt.Errorf("install: 规范化实例目录失败: %w", err)
	}
	abs = filepath.Clean(abs)

	r := &Recovery{
		InstanceDir:  abs,
		InstanceName: instanceName,
		BackupsDir:   filepath.Join(abs, BackupFolderName),
		seen:         map[string]bool{},
	}
	info, err := os.Stat(abs)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("install: 检查实例目录失败: %w", err)
	}
	r.folderExisted = err == nil && info.IsDir()

	for _, name := range []string{instanceName + ".json", instanceName + ".jar"} {
		src := filepath.Join(abs, name)
		if _, err := os.Stat(src); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("install: 检查核心文件 %s 失败: %w", src, err)
		}
		if err := os.MkdirAll(r.BackupsDir, 0o755); err != nil {
			return nil, fmt.Errorf("install: 创建备份目录失败: %w", err)
		}
		if err := copyFile(src, filepath.Join(r.BackupsDir, name)); err != nil {
			return nil, fmt.Errorf("install: 备份核心文件 %s 失败: %w", src, err)
		}
		r.backups = append(r.backups, name)
	}
	return r, nil
}

// RegisterCreated 登记一个由本次安装创建的路径；实例目录外的路径被忽略，
// 以保护共享的 libraries/ 与 assets/。
func (r *Recovery) RegisterCreated(path string) {
	if path == "" {
		return
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return
	}
	abs = filepath.Clean(abs)
	if abs != r.InstanceDir {
		rel, err := filepath.Rel(r.InstanceDir, abs)
		if err != nil || rel == ".." || len(rel) > 1 && rel[:3] == ".."+string(filepath.Separator) {
			return
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done || r.seen[abs] {
		return
	}
	r.seen[abs] = true
	r.created = append(r.created, abs)
}

// Commit 提交本次安装：清理备份目录，保留已安装的文件。
func (r *Recovery) Commit() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done {
		return nil
	}
	if err := os.RemoveAll(r.BackupsDir); err != nil {
		return fmt.Errorf("install: 清理安装备份失败: %w", err)
	}
	r.done = true
	return nil
}

// Rollback 回滚本次安装：删除登记路径、还原核心文件、清理备份与新建目录。
func (r *Recovery) Rollback() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done {
		return nil
	}
	// 先删除本次创建的路径（包括覆盖写入的核心文件），再从备份还原原始内容。
	for i := len(r.created) - 1; i >= 0; i-- {
		if err := os.RemoveAll(r.created[i]); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("install: 删除本次创建的 %s 失败: %w", r.created[i], err)
		}
	}
	for _, name := range r.backups {
		if err := copyFile(filepath.Join(r.BackupsDir, name), filepath.Join(r.InstanceDir, name)); err != nil {
			return fmt.Errorf("install: 还原核心文件 %s 失败: %w", name, err)
		}
	}
	if err := os.RemoveAll(r.BackupsDir); err != nil {
		return fmt.Errorf("install: 清理备份目录失败: %w", err)
	}
	if !r.folderExisted {
		if err := os.RemoveAll(r.InstanceDir); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("install: 删除新建实例目录失败: %w", err)
		}
	} else {
		_ = os.Remove(r.InstanceDir) // 仅在目录为空时成功，非空属正常情况
	}
	r.done = true
	return nil
}

// copyFile 以 .tmp + Rename 原子复制文件，避免中断留下半截文件。
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
