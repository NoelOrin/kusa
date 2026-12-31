package app

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/mc/install"
	"github.com/NoelOrin/kusa/internal/mc/modpack"
)

type captureModpackInstaller struct{ version, loader, loaderVer string }

func (f *captureModpackInstaller) InstallVersion(_ context.Context, version, loader, loaderVer string, _ func(install.Progress)) error {
	f.version, f.loader, f.loaderVer = version, loader, loaderVer
	return nil
}

func TestModpackExportCanBeParsedAndRestoredByInstaller(t *testing.T) {
	a, _ := newTestApp(t)
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := a.cmdCreateInstance(ctx, "srcpack", "1.20.4"); err != nil {
		t.Fatal(err)
	}
	dir, err := a.instances.Dir("srcpack")
	if err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"srcpack","gameVersion":"1.20.4","libraries":[{"name":"net.fabricmc:fabric-loader:0.15.11"}]}`
	if err := os.WriteFile(filepath.Join(dir, "srcpack.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"mods/a.jar": "mod-bytes", "config/a.cfg": "opt=1"}
	for rel, body := range files {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	dest := filepath.Join(t.TempDir(), "exported.zip")
	if err := a.cmdExportModpack(ctx, "srcpack", dest); err != nil {
		t.Fatalf("导出整合包失败: %v", err)
	}
	zr, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	_ = zr.Close()
	for _, want := range []string{"modrinth.index.json", "overrides/mods/a.jar", "overrides/config/a.cfg"} {
		if !names[want] {
			t.Fatalf("缺少 zip 条目 %s: %v", want, names)
		}
	}
	if names["instance.json"] || names["srcpack.json"] {
		t.Fatalf("整合包不应混入实例备份元数据: %v", names)
	}

	archive, cleanup, err := modpack.Unwrap(ctx, dest, 2)
	if err != nil {
		t.Fatalf("导出结果无法解包: %v", err)
	}
	defer cleanup()
	m, err := modpack.Inspect(archive)
	if err != nil {
		t.Fatalf("导出结果不是合法整合包: %v", err)
	}
	if m.Format != modpack.FormatModrinth || m.MCVersion != "1.20.4" || m.LoaderID != "fabric" || m.LoaderVersion != "0.15.11" {
		t.Fatalf("清单依赖 = %+v", m)
	}

	restored := filepath.Join(t.TempDir(), "restored")
	if err := os.MkdirAll(restored, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeInstaller := &captureModpackInstaller{}
	if err := modpack.Install(ctx, archive, m, modpack.Options{InstanceDir: restored, Env: "client", Installer: fakeInstaller}); err != nil {
		t.Fatalf("用整合包引擎回导失败: %v", err)
	}
	if fakeInstaller.version != "1.20.4" || fakeInstaller.loader != "fabric" || fakeInstaller.loaderVer != "0.15.11" {
		t.Fatalf("安装器收到参数 = %+v", fakeInstaller)
	}
	for rel, want := range files {
		b, err := os.ReadFile(filepath.Join(restored, rel))
		if err != nil || string(b) != want {
			t.Fatalf("回导文件 %s = %q, err=%v", rel, b, err)
		}
	}
}
