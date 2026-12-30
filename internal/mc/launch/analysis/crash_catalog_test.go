package analysis

import "testing"

func TestCauseCatalogSizeAndAdvice(t *testing.T) {
	causes := Causes()
	if len(causes) < 62 {
		t.Fatalf("崩溃原因数量 = %d, want >= 62", len(causes))
	}
	seen := map[Cause]bool{}
	for _, c := range causes {
		if seen[c] {
			t.Fatalf("重复原因 %q", c)
		}
		seen[c] = true
		if a := AdviceFor(c); a == "" || a == "unknown" {
			t.Fatalf("原因 %q 缺少建议映射", c)
		}
	}
	if Known(CauseUnknown) || AdviceFor("nope") != "unknown" {
		t.Fatal("未知原因处理不正确")
	}
}

func TestSpecificCausesWinOverLegacyCatchAll(t *testing.T) {
	cases := []struct {
		line string
		want Cause
	}{
		{"GLFW error: Could not create window", "glfw_error"},
		{"java.lang.StackOverflowError", "stack_overflow"},
		{"Mixin apply failed: bad transformer", "mixin_apply_failed"},
		{"No space left on device", "disk_full"},
		{"SSLHandshakeException: PKIX path building failed", "ssl_error"},
	}
	for _, tc := range cases {
		d := Diagnose([]Line{makeLine(tc.line)}, nil)
		if d.Cause != tc.want {
			t.Fatalf("Diagnose(%q) = %q, want %q", tc.line, d.Cause, tc.want)
		}
	}
}
