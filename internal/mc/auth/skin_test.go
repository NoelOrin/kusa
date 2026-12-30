package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NoelOrin/kusa/internal/config"
)

// testSkinPNG 生成一张满足 Minecraft 皮肤尺寸要求的 PNG。
func testSkinPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSetSkinRejectsNonPNG(t *testing.T) {
	err := SetSkin(context.Background(), NewOfflineProvider(), Token{AccessToken: "0", Method: MethodOffline}, []byte("not a png"), "classic")
	if err == nil {
		t.Fatal("非 PNG 皮肤应报错")
	}
}

func TestSetSkinRejectsInvalidSizeAndModel(t *testing.T) {
	valid := testSkinPNG(t, 64, 64)
	if err := SetSkin(context.Background(), NewOfflineProvider(), Token{}, valid, "weird"); err == nil {
		t.Fatal("非法模型应报错")
	}
	if err := SetSkin(context.Background(), NewOfflineProvider(), Token{}, testSkinPNG(t, 32, 32), "classic"); err == nil {
		t.Fatal("非法尺寸应报错")
	}
}

func TestSetSkinOfflineUnsupported(t *testing.T) {
	data := testSkinPNG(t, 64, 64)
	err := SetSkin(context.Background(), NewOfflineProvider(), Token{AccessToken: "0", Method: MethodOffline}, data, "classic")
	if !errors.Is(err, ErrUnsupportedMethod) {
		t.Fatalf("SetSkin() = %v, want ErrUnsupportedMethod", err)
	}
}

func TestSetSkinMicrosoftUpload(t *testing.T) {
	data := testSkinPNG(t, 64, 32)
	var gotMethod, gotAuth, gotVariant string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotVariant = r.FormValue("variant")
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer file.Close()
		body, _ := io.ReadAll(file)
		if !bytes.Equal(body, data) {
			http.Error(w, "皮肤内容不一致", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.MicrosoftClientID = "id"
	cfg.MicrosoftRedirectURI = "http://127.0.0.1:0"
	p := NewMicrosoftProvider(cfg, nil)
	p.Endpoints.SkinURL = srv.URL + "/skin"
	if err := SetSkin(context.Background(), p, Token{AccessToken: "mc-token", Method: MethodMicrosoft}, data, "slim"); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPut || gotAuth != "Bearer mc-token" || gotVariant != "slim" {
		t.Fatalf("method=%q auth=%q variant=%q", gotMethod, gotAuth, gotVariant)
	}
}

func TestSkinYggdrasilProfileParseSlimModel(t *testing.T) {
	textures, err := json.Marshal(map[string]any{
		"textures": map[string]any{
			"SKIN": map[string]any{
				"url":      "https://textures.example/skin.png",
				"metadata": map[string]string{"model": "slim"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	profile := map[string]any{
		"id":   "550e8400e29b41d4a716446655440000",
		"name": "Alex",
		"properties": []map[string]string{
			{"name": "textures", "value": base64.StdEncoding.EncodeToString(textures)},
		},
	}
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/authserver/validate" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/session/minecraft/profile/") {
			gotPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(profile)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	dir := filepath.Join(t.TempDir(), "secrets")
	secrets := NewCredentialStore(dir, newFakeKeyProtector(8))
	meta := newMemoryAccountStore()
	uuid := "550e8400-e29b-41d4-a716-446655440000"
	account := Account{ID: uuid, Method: MethodYggdrasil, Username: "Alex", UUID: uuid, Server: srv.URL}
	if err := meta.UpsertAccount(context.Background(), account); err != nil {
		t.Fatal(err)
	}
	if err := secrets.Save(context.Background(), uuid, Token{AccessToken: "acc", RefreshToken: "cli", Method: MethodYggdrasil}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(map[Method]Provider{MethodYggdrasil: NewYggdrasilProvider(srv.URL)}, secrets, meta)
	skin, err := m.Skin(context.Background(), uuid)
	if err != nil {
		t.Fatal(err)
	}
	if skin.PlayerName != "Alex" || skin.UUID != uuid || skin.TextureURL != "https://textures.example/skin.png" || skin.Model != "slim" {
		t.Fatalf("Skin() = %+v", skin)
	}
	if gotPath != "/session/minecraft/profile/550e8400e29b41d4a716446655440000" {
		t.Fatalf("请求路径 = %q", gotPath)
	}
}

func TestSkinMicrosoftProfileParseSlimModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/profile" || r.Header.Get("Authorization") != "Bearer mc-token" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":   "550e8400e29b41d4a716446655440000",
			"name": "Steve",
			"skins": []map[string]string{{
				"url":     "https://textures.example/skin.png",
				"variant": "slim",
			}},
		})
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.MicrosoftClientID = "id"
	cfg.MicrosoftRedirectURI = "http://127.0.0.1:0"
	p := NewMicrosoftProvider(cfg, nil)
	p.Endpoints.ProfileURL = srv.URL + "/profile"

	dir := filepath.Join(t.TempDir(), "secrets")
	secrets := NewCredentialStore(dir, newFakeKeyProtector(9))
	meta := newMemoryAccountStore()
	uuid := "550e8400-e29b-41d4-a716-446655440000"
	account := Account{ID: uuid, Method: MethodMicrosoft, Username: "Steve", UUID: uuid}
	if err := meta.UpsertAccount(context.Background(), account); err != nil {
		t.Fatal(err)
	}
	if err := secrets.Save(context.Background(), uuid, Token{AccessToken: "mc-token", Method: MethodMicrosoft, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(map[Method]Provider{MethodMicrosoft: p}, secrets, meta)
	skin, err := m.Skin(context.Background(), uuid)
	if err != nil {
		t.Fatal(err)
	}
	if skin.PlayerName != "Steve" || skin.UUID != uuid || skin.TextureURL != "https://textures.example/skin.png" || skin.Model != "slim" {
		t.Fatalf("Skin() = %+v", skin)
	}
}

func TestManagerSetSkinUploadsForMicrosoft(t *testing.T) {
	data := testSkinPNG(t, 64, 64)
	var gotAuth, gotVariant string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotVariant = r.FormValue("variant")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cfg := config.Default()
	cfg.MicrosoftClientID = "id"
	cfg.MicrosoftRedirectURI = "http://127.0.0.1:0"
	p := NewMicrosoftProvider(cfg, nil)
	p.Endpoints.SkinURL = srv.URL + "/skin"

	uuid := "550e8400-e29b-41d4-a716-446655440000"
	meta := newMemoryAccountStore()
	if err := meta.UpsertAccount(context.Background(), Account{ID: uuid, Method: MethodMicrosoft, Username: "Steve", UUID: uuid}); err != nil {
		t.Fatal(err)
	}
	secrets := NewCredentialStore(filepath.Join(t.TempDir(), "secrets"), newFakeKeyProtector(10))
	if err := secrets.Save(context.Background(), uuid, Token{AccessToken: "mc-token", Method: MethodMicrosoft, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(map[Method]Provider{MethodMicrosoft: p}, secrets, meta)
	if err := m.SetSkin(context.Background(), uuid, data, "slim"); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer mc-token" || gotVariant != "slim" {
		t.Fatalf("auth=%q variant=%q", gotAuth, gotVariant)
	}
}

func TestManagerSetSkinRejectsOffline(t *testing.T) {
	uuid := "550e8400-e29b-41d4-a716-446655440000"
	meta := newMemoryAccountStore()
	if err := meta.UpsertAccount(context.Background(), Account{ID: uuid, Method: MethodOffline, Username: "Steve", UUID: uuid}); err != nil {
		t.Fatal(err)
	}
	secrets := NewCredentialStore(filepath.Join(t.TempDir(), "secrets"), newFakeKeyProtector(11))
	if err := secrets.Save(context.Background(), uuid, Token{AccessToken: "0", Method: MethodOffline}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(map[Method]Provider{MethodOffline: NewOfflineProvider()}, secrets, meta)
	err := m.SetSkin(context.Background(), uuid, testSkinPNG(t, 64, 64), "classic")
	if !errors.Is(err, ErrUnsupportedMethod) {
		t.Fatalf("SetSkin() = %v, want ErrUnsupportedMethod", err)
	}
}
