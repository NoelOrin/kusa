package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/NoelOrin/kusa/internal/platform"
	"github.com/NoelOrin/kusa/internal/store"
)

// CredentialStore 管理 secrets/<id>.enc 的加密原子读写。
type CredentialStore struct {
	// SecretsDir 是 <platform.DataDir()>/secrets 目录。
	SecretsDir string
	// Protector 是平台密钥保护器；为空或不可用时明确报错，不降级明文。
	Protector platform.KeyProtector
}

// NewCredentialStore 创建凭据存储。
func NewCredentialStore(secretsDir string, protector platform.KeyProtector) *CredentialStore {
	return &CredentialStore{SecretsDir: secretsDir, Protector: protector}
}

// validSecretID 校验账号 ID 是否可安全作为单段文件名。
func validSecretID(id string) bool {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, "/\\") {
		return false
	}
	for _, r := range id {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.'
		if !ok {
			return false
		}
	}
	return true
}

// Save 把令牌加密写入 secrets/<id>.enc，文件权限 0600 并原子替换。
func (s *CredentialStore) Save(ctx context.Context, id string, tok Token) error {
	if !validSecretID(id) {
		return fmt.Errorf("auth: 非法凭据 id %q", id)
	}
	body, err := json.Marshal(tok)
	if err != nil {
		return fmt.Errorf("auth: 序列化凭据 %q: %w", id, err)
	}
	if err := store.PutSecret(ctx, s.SecretsDir, s.Protector, id, body); err != nil {
		return fmt.Errorf("auth: 保存凭据 %q: %w: %w", id, ErrSecretStore, err)
	}
	return nil
}

// Load 读取并解密 secrets/<id>.enc；解密或解析失败返回 ErrSecretStore。
func (s *CredentialStore) Load(ctx context.Context, id string) (Token, error) {
	if !validSecretID(id) {
		return Token{}, fmt.Errorf("auth: 非法凭据 id %q", id)
	}
	body, err := store.GetSecret(ctx, s.SecretsDir, s.Protector, id)
	if err != nil {
		return Token{}, fmt.Errorf("auth: 读取凭据 %q: %w: %w", id, ErrSecretStore, err)
	}
	var tok Token
	if err := json.Unmarshal(body, &tok); err != nil {
		return Token{}, fmt.Errorf("auth: 解析凭据 %q: %w: %w", id, ErrSecretStore, err)
	}
	return tok, nil
}

// Delete 删除 secrets/<id>.enc，文件不存在视为成功。
func (s *CredentialStore) Delete(_ context.Context, id string) error {
	if !validSecretID(id) {
		return fmt.Errorf("auth: 非法凭据 id %q", id)
	}
	err := os.Remove(filepath.Join(s.SecretsDir, id+".enc"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("auth: 删除凭据 %q: %w", id, err)
	}
	return nil
}

// List 返回 secrets 目录下所有凭据对应的账号 ID，按字典序排列。
func (s *CredentialStore) List(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.SecretsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("auth: 读取凭据目录: %w", err)
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".enc") {
			continue
		}
		ids = append(ids, strings.TrimSuffix(entry.Name(), ".enc"))
	}
	sort.Strings(ids)
	return ids, nil
}
