package modpack

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// makeZipBytes 按固定顺序生成 zip 字节内容，便于构造嵌套归档。
func makeZipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		w, err := zw.Create(k)
		if err != nil {
			t.Fatalf("create %s: %v", k, err)
		}
		if _, err := w.Write([]byte(files[k])); err != nil {
			t.Fatalf("write %s: %v", k, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

// makeZip 把文件集合写成临时 zip 并返回路径。
func makeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pack.zip")
	if err := os.WriteFile(path, makeZipBytes(t, files), 0o644); err != nil {
		t.Fatalf("write zip: %v", err)
	}
	return path
}

// overrideDests 把覆盖列表归一为 dest -> source 便于断言。
func overrideDests(m Manifest) map[string]string {
	out := make(map[string]string, len(m.Overrides))
	for _, o := range m.Overrides {
		out[o.Dest] = o.Source
	}
	return out
}
