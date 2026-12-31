package config

import "testing"

func TestJavaPathsRoundTripAndValidate(t *testing.T) {
	root := t.TempDir()
	cfg := Default()
	cfg.JavaPaths = []string{"/opt/jdk-17/bin/java", "/opt/jdk-21/bin/java"}
	if err := Save(root, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.JavaPaths) != 2 || got.JavaPaths[0] != cfg.JavaPaths[0] || got.JavaPaths[1] != cfg.JavaPaths[1] {
		t.Fatalf("JavaPaths = %+v", got.JavaPaths)
	}
	cfg.JavaPaths = []string{"  "}
	if err := cfg.Validate(); err == nil {
		t.Fatal("空白 Java 路径应校验失败")
	}
}
