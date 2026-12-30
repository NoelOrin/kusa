package launch

import (
	"reflect"
	"strings"
	"testing"
)

func TestAutoJoinStyleForVersion(t *testing.T) {
	cases := []struct {
		version string
		want    autoJoinStyle
	}{
		{"1.20.4", autoJoinQuickPlay},
		{"1.20", autoJoinQuickPlay},
		{"1.20-pre1", autoJoinQuickPlay},
		{"1.21.2-rc1", autoJoinQuickPlay},
		{"26.1", autoJoinQuickPlay},
		{"23w14a", autoJoinQuickPlay},
		{"23w15a", autoJoinQuickPlay},
		{"24w03a", autoJoinQuickPlay},
		{"26w2a", autoJoinQuickPlay},
		{"1.19.4", autoJoinLegacy},
		{"1.12.2", autoJoinLegacy},
		{"1.6.1", autoJoinLegacy},
		{"1.6.1-pre1", autoJoinLegacy},
		{"23w13a", autoJoinLegacy},
		{"13w16a", autoJoinLegacy},
		{"1.6", autoJoinUnsupported},
		{"1.5.2", autoJoinUnsupported},
		{"b1.7.3", autoJoinUnsupported},
		{"13w15a", autoJoinUnsupported},
		{"", autoJoinUnsupported},
		{"fabric-loader-0.16.0-1.20.4", autoJoinUnsupported},
	}
	for _, tc := range cases {
		if got := autoJoinStyleFor(tc.version); got != tc.want {
			t.Errorf("autoJoinStyleFor(%q) = %v, want %v", tc.version, got, tc.want)
		}
	}
}

func TestAutoJoinArgs(t *testing.T) {
	cases := []struct {
		name    string
		addr    string
		version string
		want    []string
		wantErr bool
	}{
		{"现代版本显式端口", "mc.example.com:25566", "1.20.4", []string{"--quickPlayMultiplayer", "mc.example.com:25566"}, false},
		{"现代版本默认端口", "mc.example.com", "1.20.4", []string{"--quickPlayMultiplayer", "mc.example.com:25565"}, false},
		{"现代版本 IPv6", "[::1]:25567", "1.20.4", []string{"--quickPlayMultiplayer", "[::1]:25567"}, false},
		{"旧版本显式端口", "mc.example.com:25566", "1.19.4", []string{"--server", "mc.example.com", "--port", "25566"}, false},
		{"旧版本默认端口", "mc.example.com", "1.12.2", []string{"--server", "mc.example.com", "--port", "25565"}, false},
		{"旧版本 IPv6", "[::1]:25567", "1.19.4", []string{"--server", "::1", "--port", "25567"}, false},
		{"地址非法", "bad host", "1.20.4", nil, true},
		{"版本不支持", "mc.example.com", "1.5.2", nil, true},
		{"版本未知", "mc.example.com", "", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := autoJoinArgs(tc.addr, tc.version)
			if (err != nil) != tc.wantErr {
				t.Fatalf("autoJoinArgs err = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), "自动进入服务器") {
				t.Fatalf("错误信息应说明自动进入服务器: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("autoJoinArgs = %v, want %v", got, tc.want)
			}
		})
	}
}
