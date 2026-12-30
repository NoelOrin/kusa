package install

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckpointRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "1.20.4.json")
	in := Checkpoint{
		VersionID: "1.20.4",
		Stage:     StageDownload,
		Created:   []string{filepath.Join("versions", "1.20.4", "natives")},
	}
	if err := SaveCheckpoint(path, in); err != nil {
		t.Fatal(err)
	}
	got, err := LoadCheckpoint(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionID != in.VersionID || got.Stage != in.Stage {
		t.Fatalf("检查点 = %+v, want %+v", got, in)
	}
	if len(got.Created) != 1 || got.Created[0] != in.Created[0] {
		t.Fatalf("Created = %+v", got.Created)
	}
	if got.UpdatedAt.IsZero() {
		t.Fatal("UpdatedAt 应写入时间")
	}
}

func TestLoadCheckpointRejectsCorruptJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadCheckpoint(path)
	if !errors.Is(err, ErrCheckpointCorrupt) {
		t.Fatalf("损坏检查点应返回 ErrCheckpointCorrupt: %v", err)
	}
}

func TestLoadCheckpointMissingReturnsZero(t *testing.T) {
	got, err := LoadCheckpoint(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Stage != "" || got.VersionID != "" {
		t.Fatalf("缺失检查点应返回零值: %+v", got)
	}
}

func TestLoadCheckpointRejectsUnknownStage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad-stage.json")
	if err := os.WriteFile(path, []byte(`{"versionId":"x","stage":"bogus"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCheckpoint(path); !errors.Is(err, ErrCheckpointCorrupt) {
		t.Fatalf("未知阶段应视为损坏: %v", err)
	}
}
