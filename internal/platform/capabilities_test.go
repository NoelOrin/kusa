package platform

import (
	"reflect"
	"testing"
)

func TestGPUPrefEnum(t *testing.T) {
	want := map[GPUPref]string{
		GPUAuto:       "auto",
		GPUHighPerf:   "high",
		GPUIntegrated: "integrated",
	}
	for pref, text := range want {
		if string(pref) != text {
			t.Errorf("GPUPref = %q, want %q", pref, text)
		}
	}
	if err := validateGPUPref(GPUAuto); err != nil {
		t.Errorf("GPUAuto 应合法: %v", err)
	}
	if err := validateGPUPref(GPUPref("invalid")); err == nil {
		t.Error("未知 GPU 偏好应报错")
	}
}

func TestParseFileDialogFilter(t *testing.T) {
	cases := []struct {
		filter string
		want   []string
	}{
		{"", nil},
		{"*.png;*.jpg", []string{"PNG", "JPG"}},
		{"图片 (*.png;*.JPG)|*.png;*.JPG|所有文件 (*.*)|*.*", []string{"PNG", "JPG"}},
		{"Text (*.txt)|*.txt", []string{"TXT"}},
	}
	for _, tc := range cases {
		if got := parseFileDialogFilter(tc.filter); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseFileDialogFilter(%q) = %v, want %v", tc.filter, got, tc.want)
		}
	}
}

func TestWindowsDialogFilter(t *testing.T) {
	if got := windowsDialogFilter("*.png;*.jpg"); got != "文件 (*.png;*.jpg)|*.png;*.jpg" {
		t.Errorf("windowsDialogFilter = %q", got)
	}
	if got := windowsDialogFilter("所有文件 (*.*)|*.*"); got != "所有文件 (*.*)|*.*" {
		t.Errorf("windowsDialogFilter = %q", got)
	}
}

func TestFindAppBundle(t *testing.T) {
	if got := findAppBundle("/Applications/My Game.app/Contents/MacOS/My Game"); got != "/Applications/My Game.app" {
		t.Errorf("findAppBundle = %q", got)
	}
	if got := findAppBundle("/Applications/My Game.app"); got != "/Applications/My Game.app" {
		t.Errorf("findAppBundle = %q", got)
	}
	if got := findAppBundle("/usr/bin/java"); got != "" {
		t.Errorf("findAppBundle = %q, want empty", got)
	}
}
