package version

import "testing"

func TestMatchOSVersionEscapedRegex(t *testing.T) {
	if !matchOSVersion(`^10\.`, "10.0.19045") {
		t.Fatal("转义点号正则应匹配 Windows 10")
	}
	if matchOSVersion(`^10\.`, "6.1.7601") {
		t.Fatal("Windows 7 不应匹配")
	}
}

func TestMatchOSVersionCharacterClass(t *testing.T) {
	if !matchOSVersion(`^10\.0\.1904[5-9]`, "10.0.19045") {
		t.Fatal("字符类正则应匹配 19045")
	}
	if matchOSVersion(`^10\.0\.1904[5-9]`, "10.0.19040") {
		t.Fatal("字符类正则不应匹配 19040")
	}
}

func TestMatchOSVersionInvalidPattern(t *testing.T) {
	if matchOSVersion("^[", "10.0") {
		t.Fatal("非法正则应视为不匹配")
	}
}
