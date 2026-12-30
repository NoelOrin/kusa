package serveraddr

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in      string
		host    string
		port    uint16
		wantErr bool
	}{
		{in: "mc.example.com", host: "mc.example.com", port: 25565},
		{in: "  mc.example.com:25566  ", host: "mc.example.com", port: 25566},
		{in: "127.0.0.1", host: "127.0.0.1", port: 25565},
		{in: "192.168.1.5:25565", host: "192.168.1.5", port: 25565},
		{in: "[::1]", host: "::1", port: 25565},
		{in: "[2001:db8::1]:25567", host: "2001:db8::1", port: 25567},
		{in: "", wantErr: true},
		{in: "   ", wantErr: true},
		{in: ":25565", wantErr: true},
		{in: "mc.example.com:", wantErr: true},
		{in: "mc.example.com:0", wantErr: true},
		{in: "mc.example.com:65536", wantErr: true},
		{in: "mc.example.com:abc", wantErr: true},
		{in: "mc.example.com:25565:1", wantErr: true},
		{in: "bad..host", wantErr: true},
		{in: "-bad.example.com", wantErr: true},
		{in: "bad host", wantErr: true},
		{in: "[::1", wantErr: true},
		{in: "::1:25565", wantErr: true},
	}
	for _, tc := range cases {
		host, port, err := Parse(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("Parse(%q) err = %v, wantErr %v", tc.in, err, tc.wantErr)
			continue
		}
		if err == nil && (host != tc.host || port != tc.port) {
			t.Errorf("Parse(%q) = (%q, %d), want (%q, %d)", tc.in, host, port, tc.host, tc.port)
		}
	}
}

func TestFormat(t *testing.T) {
	if got := Format("mc.example.com", 25565); got != "mc.example.com:25565" {
		t.Fatalf("Format 域名 = %q", got)
	}
	if got := Format("::1", 25566); got != "[::1]:25566" {
		t.Fatalf("Format IPv6 = %q", got)
	}
}
