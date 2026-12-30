package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/NoelOrin/kusa/internal/platform"
)

// fakeKeyProtector 用 AES-256-GCM 模拟平台密钥保护器；wrongKey 用于验证解密失败。
type fakeKeyProtector struct {
	key         [32]byte
	unsupported bool
}

func newFakeKeyProtector(seed byte) *fakeKeyProtector {
	var k fakeKeyProtector
	for i := range k.key {
		k.key[i] = seed + byte(i)
	}
	return &k
}

func (p *fakeKeyProtector) Protect(plaintext []byte) ([]byte, error) {
	if p.unsupported {
		return nil, fmt.Errorf("auth: 模拟密钥保护不可用: %w", platform.ErrUnsupported)
	}
	block, err := aes.NewCipher(p.key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

func (p *fakeKeyProtector) Unprotect(ciphertext []byte) ([]byte, error) {
	if p.unsupported {
		return nil, fmt.Errorf("auth: 模拟密钥保护不可用: %w", platform.ErrUnsupported)
	}
	block, err := aes.NewCipher(p.key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(ciphertext) < gcm.NonceSize() {
		return nil, fmt.Errorf("auth: 密文长度不足")
	}
	return gcm.Open(nil, ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():], nil)
}

type unsupportedProtector struct{}

func (unsupportedProtector) Protect([]byte) ([]byte, error) {
	return nil, fmt.Errorf("auth: 测试用不支持: %w", platform.ErrUnsupported)
}
func (unsupportedProtector) Unprotect([]byte) ([]byte, error) {
	return nil, fmt.Errorf("auth: 测试用不支持: %w", platform.ErrUnsupported)
}

type memoryAccountStore struct {
	mu      sync.Mutex
	records map[string]Account
	active  string
	fail    error
}

func newMemoryAccountStore() *memoryAccountStore {
	return &memoryAccountStore{records: make(map[string]Account)}
}

func (s *memoryAccountStore) ListAccounts(context.Context) ([]Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return nil, s.fail
	}
	out := make([]Account, 0, len(s.records))
	for _, a := range s.records {
		out = append(out, a)
	}
	return out, nil
}

func (s *memoryAccountStore) UpsertAccount(_ context.Context, a Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return s.fail
	}
	s.records[a.ID] = a
	return nil
}

func (s *memoryAccountStore) DeleteAccount(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return s.fail
	}
	if _, ok := s.records[id]; !ok {
		return fmt.Errorf("auth: 账号 %s: %w", id, ErrAccountNotFound)
	}
	delete(s.records, id)
	return nil
}

func (s *memoryAccountStore) ActiveID(context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active, s.fail
}

func (s *memoryAccountStore) SetActiveID(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return s.fail
	}
	s.active = id
	return nil
}

func TestTokenFieldsMicrosoft(t *testing.T) {
	id := Identity{
		Account: Account{ID: "m-1", Method: MethodMicrosoft, Username: "Steve", UUID: "550e8400-e29b-41d4-a716-446655440000", XUID: "2535436805193728"},
		Token:   Token{AccessToken: "secret-mc-token", Method: MethodMicrosoft},
	}
	player, uuid, token, xuid, userType, clientID, session := id.TokenFields()
	if player != "Steve" || uuid != "550e8400e29b41d4a716446655440000" || token != "secret-mc-token" || xuid != "2535436805193728" || userType != "mojang" || clientID != "" || session != "secret-mc-token" {
		t.Fatalf("TokenFields() = %q %q %q %q %q %q %q", player, uuid, token, xuid, userType, clientID, session)
	}
	for _, field := range []string{player, uuid, xuid, userType, clientID} {
		if strings.Contains(field, "secret-mc-token") {
			t.Fatalf("令牌泄漏到非令牌字段: %q", field)
		}
	}
}

func TestTokenFieldsYggdrasil(t *testing.T) {
	id := Identity{
		Account: Account{ID: "y-1", Method: MethodYggdrasil, Username: "Alex", UUID: "550e8400e29b41d4a716446655440000"},
		Token:   Token{AccessToken: "ygg-token", RefreshToken: "ygg-refresh", Method: MethodYggdrasil},
	}
	_, uuid, token, xuid, userType, clientID, session := id.TokenFields()
	if uuid != "550e8400e29b41d4a716446655440000" || token != "ygg-token" || xuid != "" || userType != "legacy" || clientID != "" || session != "ygg-token" {
		t.Fatalf("TokenFields() = %q %q %q %q %q %q", uuid, token, xuid, userType, clientID, session)
	}
	if strings.Contains(session, "ygg-refresh") {
		t.Fatal("刷新令牌不得进入 auth_session")
	}
}

func TestTokenFieldsOffline(t *testing.T) {
	id := Identity{
		Account: Account{ID: "offline-1", Method: MethodOffline, Username: "Notch", UUID: OfflineUUID("Notch")},
		Token:   Token{AccessToken: "0", Method: MethodOffline},
	}
	player, uuid, token, _, userType, clientID, session := id.TokenFields()
	if player != "Notch" || uuid != strings.ReplaceAll(OfflineUUID("Notch"), "-", "") || token != "0" || userType != "legacy" || clientID != "" || session != "0" {
		t.Fatalf("TokenFields() = %q %q %q %q %q %q", player, uuid, token, userType, clientID, session)
	}
}

func TestOfflineUUIDDeterministic(t *testing.T) {
	a := OfflineUUID("Notch")
	if a != OfflineUUID("Notch") {
		t.Fatal("同名离线 UUID 不稳定")
	}
	if a == OfflineUUID("notch") {
		t.Fatal("大小写不同的用户名不应得到相同 UUID")
	}
	if len(a) != 36 || a[14] != '5' || a[19] != '8' && a[19] != '9' && a[19] != 'a' && a[19] != 'b' {
		t.Fatalf("不是规范 UUIDv5: %q", a)
	}
	// 与 google/uuid.NewSHA1(uuid.NameSpaceURL, []byte("offline:Notch")) 对齐。
	if a != "7b9e6fac-e952-5eb0-baf9-2875cd1578b3" {
		t.Fatalf("OfflineUUID(Notch) = %q, want 7b9e6fac-e952-5eb0-baf9-2875cd1578b3", a)
	}
}
