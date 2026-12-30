package version

import "testing"

func TestAllowedWithoutRules(t *testing.T) {
	if !Allowed(nil, Environment{OS: "darwin"}) {
		t.Fatal("无规则应放行")
	}
}

func TestAllowedMatchesOS(t *testing.T) {
	rules := []Rule{{Action: "allow", OS: &OSRule{Name: "windows"}}}

	if Allowed(rules, Environment{OS: "windows"}) != true {
		t.Fatal("windows 上应放行")
	}
	if Allowed(rules, Environment{OS: "darwin"}) != false {
		t.Fatal("darwin 上应拒绝")
	}
}

func TestAllowedDisallowOverrides(t *testing.T) {
	rules := []Rule{
		{Action: "allow"},
		{Action: "disallow", OS: &OSRule{Name: "darwin"}},
	}

	if Allowed(rules, Environment{OS: "darwin"}) {
		t.Fatal("darwin 被显式 disallow，应拒绝")
	}
	if !Allowed(rules, Environment{OS: "windows"}) {
		t.Fatal("windows 只命中 allow，应放行")
	}
}

func TestAllowedMatchesArch(t *testing.T) {
	rules := []Rule{{Action: "allow", OS: &OSRule{Name: "darwin", Arch: "arm64"}}}

	if !Allowed(rules, Environment{OS: "darwin", Arch: "arm64"}) {
		t.Fatal("arm64 应放行")
	}
	if Allowed(rules, Environment{OS: "darwin", Arch: "x64"}) {
		t.Fatal("x64 应拒绝")
	}
}

func TestAllowedMatchesFeatures(t *testing.T) {
	rules := []Rule{{Action: "allow", Features: map[string]bool{"has_custom_resolution": true}}}

	if !Allowed(rules, Environment{Features: map[string]bool{"has_custom_resolution": true}}) {
		t.Fatal("特性开启时应放行")
	}
	if Allowed(rules, Environment{}) {
		t.Fatal("特性关闭时应拒绝")
	}
}

func TestAllowedOSVersionPrefix(t *testing.T) {
	rules := []Rule{{Action: "allow", OS: &OSRule{Name: "windows", Version: "^10."}}}

	if !Allowed(rules, Environment{OS: "windows", OSVersion: "10.0.19045"}) {
		t.Fatal("Windows 10 应放行")
	}
	if Allowed(rules, Environment{OS: "windows", OSVersion: "6.1.7601"}) {
		t.Fatal("Windows 7 应拒绝")
	}
}

func TestArgumentUnmarshalPlainString(t *testing.T) {
	var a Argument
	if err := a.UnmarshalJSON([]byte(`"--username"`)); err != nil {
		t.Fatal(err)
	}
	if a.Value != "--username" {
		t.Fatalf("Value = %q", a.Value)
	}
	if got := a.Strings(); len(got) != 1 || got[0] != "--username" {
		t.Fatalf("Strings() = %v", got)
	}
}

func TestArgumentUnmarshalObject(t *testing.T) {
	raw := `{"value":["--demo"],"rules":[{"action":"allow","os":{"name":"windows"}}]}`
	var a Argument
	if err := a.UnmarshalJSON([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	if len(a.Values) != 1 || a.Values[0] != "--demo" {
		t.Fatalf("Values = %v", a.Values)
	}
	if len(a.Rules) != 1 {
		t.Fatalf("Rules = %+v", a.Rules)
	}
}

func TestArgumentRejectsGarbage(t *testing.T) {
	var a Argument
	if err := a.UnmarshalJSON([]byte("42")); err == nil {
		t.Fatal("非法形态应报错")
	}
}
