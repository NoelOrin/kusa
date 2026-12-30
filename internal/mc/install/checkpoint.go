package install

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Checkpoint 记录一次安装已完成的阶段与本次创建的路径，支撑断点续装。
type Checkpoint struct {
	VersionID string    `json:"versionId"`
	Stage     Stage     `json:"stage"`
	Created   []string  `json:"created"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// LoadCheckpoint 读取检查点；文件不存在时返回零值，内容损坏时返回 ErrCheckpointCorrupt。
func LoadCheckpoint(path string) (Checkpoint, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Checkpoint{}, nil
		}
		return Checkpoint{}, fmt.Errorf("install: 读取检查点 %s 失败: %w", path, err)
	}
	var c Checkpoint
	if err := json.Unmarshal(data, &c); err != nil {
		return Checkpoint{}, fmt.Errorf("install: 解析检查点 %s 失败: %w: %w", path, ErrCheckpointCorrupt, err)
	}
	if c.Stage != "" && !validStage(c.Stage) {
		return Checkpoint{}, fmt.Errorf("install: 检查点 %s 阶段 %q 非法: %w", path, c.Stage, ErrCheckpointCorrupt)
	}
	return c, nil
}

// SaveCheckpoint 原子写入检查点，并记录写入时间。
func SaveCheckpoint(path string, c Checkpoint) error {
	c.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("install: 序列化检查点失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("install: 创建检查点目录失败: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("install: 写入检查点 %s 失败: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("install: 提交检查点 %s 失败: %w", path, err)
	}
	return nil
}
