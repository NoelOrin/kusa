package java

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/NoelOrin/kusa/internal/config"
	"github.com/NoelOrin/kusa/internal/mc/version"
)

func TestRequirementFromManifest(t *testing.T) {
	m := version.Manifest{JavaVersion: &version.JavaVersion{Component: "java-runtime-gamma", MajorVersion: 17}}
	req, ok := RequirementFromManifest(m)
	if !ok || req.Component != "java-runtime-gamma" || req.Major != 17 {
		t.Fatalf("req = %+v ok=%v", req, ok)
	}
	if _, ok := RequirementFromManifest(version.Manifest{}); ok {
		t.Fatal("缺 JavaVersion 应返回 false")
	}
	if _, ok := RequirementFromManifest(version.Manifest{JavaVersion: &version.JavaVersion{MajorVersion: 0}}); ok {
		t.Fatal("MajorVersion=0 应返回 false")
	}
}

func TestSatisfies(t *testing.T) {
	req := Requirement{Major: 17}
	if !Satisfies(Runtime{MajorVersion: 17}, req) || !Satisfies(Runtime{MajorVersion: 21}, req) {
		t.Fatal("17/21 应满足 17")
	}
	if Satisfies(Runtime{MajorVersion: 8}, req) {
		t.Fatal("8 不应满足 17")
	}
}

func TestPickPrecedence(t *testing.T) {
	root := t.TempDir()
	j17 := writeFakeJava(t, filepath.Join(root, "jdk-17"), "17.0.9")
	j8 := writeFakeJava(t, filepath.Join(root, "jdk-8"), "1.8.0_392")
	req := Requirement{Major: 17}

	rt, err := Pick(context.Background(), config.Launcher{JavaPath: j17}, req, Options{})
	if err != nil || rt.MajorVersion != 17 || rt.Path != j17 {
		t.Fatalf("Pick(17) = %+v, %v", rt, err)
	}
	if _, err := Pick(context.Background(), config.Launcher{JavaPath: j8}, req, Options{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("手选 Java 8 应报 ErrNotFound，得到 %v", err)
	}
}

func TestResolvePreferenceMatrix(t *testing.T) {
	root := t.TempDir()
	j17 := writeFakeJava(t, filepath.Join(root, "jdk-17"), "17.0.9")
	j8 := writeFakeJava(t, filepath.Join(root, "jdk-8"), "1.8.0_392")
	req := Requirement{Major: 17}
	result := ScanResult{Runtimes: []Runtime{
		{Path: j8, MajorVersion: 8},
		{Path: j17, MajorVersion: 17},
	}}

	rt, err := ResolvePreference(context.Background(), j17, j8, req, result)
	if err != nil || rt.Path != j17 {
		t.Fatalf("实例手选优先失败: %+v %v", rt, err)
	}
	rt, err = ResolvePreference(context.Background(), "", j17, req, ScanResult{})
	if err != nil || rt.Path != j17 {
		t.Fatalf("全局手选失败: %+v %v", rt, err)
	}
	rt, err = ResolvePreference(context.Background(), "", "", req, result)
	if err != nil || rt.Path != j17 {
		t.Fatalf("自动选择失败: %+v %v", rt, err)
	}
	// 实例手选 8 不满足需求：报错且不回退到扫描结果里的 17。
	if _, err := ResolvePreference(context.Background(), j8, "", req, result); !errors.Is(err, ErrNotFound) {
		t.Fatalf("手选不满足应报 ErrNotFound，得到 %v", err)
	}
	if _, err := ResolvePreference(context.Background(), filepath.Join(root, "missing"), "", req, result); err == nil {
		t.Fatal("手选不存在路径应报错")
	}
	if _, err := ResolvePreference(context.Background(), "", "", req, ScanResult{Runtimes: []Runtime{{Path: j8, MajorVersion: 8}}}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("自动选择无满足应报 ErrNotFound，得到 %v", err)
	}
}
