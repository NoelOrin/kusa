package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestInstanceVersionInfoReadsLocalInheritanceChain(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		dir := filepath.Join(a.Root, "versions", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("1.20.4", `{"id":"1.20.4","type":"release"}`)
	write("fabric-loader-0.15.11-1.20.4", `{"id":"fabric-loader-0.15.11-1.20.4","inheritsFrom":"1.20.4","libraries":[{"name":"net.fabricmc:fabric-loader:0.15.11"}]}`)
	write("pack", `{"id":"pack","inheritsFrom":"fabric-loader-0.15.11-1.20.4"}`)

	gameVersion, loaderID := a.instanceVersionInfo("pack")
	if gameVersion != "1.20.4" || loaderID != "fabric" {
		t.Fatalf("instanceVersionInfo(pack) = %q/%q", gameVersion, loaderID)
	}
	if got := a.localGameVersion("pack"); got != gameVersion {
		t.Fatalf("localGameVersion(pack) = %q, want %q", got, gameVersion)
	}

	// 父版本本地缺失时只读本地清单：原版版本按 localGameVersion 语义停在缺失的父 id，
	// 加载器仍可从已读取的子清单库推断，不触发网络请求。
	write("orphan", `{"id":"orphan","inheritsFrom":"missing-parent","libraries":[{"name":"net.fabricmc:fabric-loader:0.15.11"}]}`)
	gameVersion, loaderID = a.instanceVersionInfo("orphan")
	if gameVersion != "missing-parent" || loaderID != "fabric" {
		t.Fatalf("instanceVersionInfo(orphan) = %q/%q", gameVersion, loaderID)
	}
	if got := a.localGameVersion("orphan"); got != gameVersion {
		t.Fatalf("localGameVersion(orphan) = %q, want %q", got, gameVersion)
	}
}
