package analysis

import "testing"

func makeLine(msg string) Line {
	return Line{Seq: 1, Level: LevelError, Message: msg, Raw: msg}
}

func TestDiagnoseCauses(t *testing.T) {
	cases := []struct {
		name string
		line string
		want Cause
	}{
		{"oom", "java.lang.OutOfMemoryError: Java heap space", CauseOutOfMemory},
		{"class version", "java.lang.UnsupportedClassVersionError: compiled by a more recent version of the Java Runtime", CauseUnsupportedClassVersion},
		{"missing library", "java.lang.NoClassDefFoundError: foo/Bar", CauseMissingLibrary},
		{"native library", "java.lang.UnsatisfiedLinkError: Failed to load native library", CauseNativeLibrary},
		{"mod conflict", "net.fabricmc.loader.impl.FormattedException: Mod resolution encountered an incompatible mod set", CauseModConflict},
		{"auth expired", "com.mojang.authlib.exceptions.AuthenticationException: Invalid token", CauseAuthExpired},
		{"corrupt world", "java.io.IOException: Region file chunk is corrupt", CauseCorruptWorld},
		{"unknown", "some random error", CauseUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := Diagnose([]Line{makeLine(tc.line)}, nil)
			if d.Cause != tc.want {
				t.Fatalf("Cause = %q, want %q", d.Cause, tc.want)
			}
			if tc.want == CauseUnknown {
				if len(d.Evidence) != 0 {
					t.Fatalf("未知原因不应有证据: %+v", d.Evidence)
				}
				return
			}
			if len(d.Evidence) != 1 || d.Evidence[0] != tc.line {
				t.Fatalf("Evidence = %+v", d.Evidence)
			}
		})
	}
}

func TestDiagnoseEvidenceOrderAndDedup(t *testing.T) {
	lines := []Line{
		makeLine("first OutOfMemoryError"),
		makeLine("other info"),
		makeLine("second OutOfMemoryError"),
		makeLine("first OutOfMemoryError"),
	}
	d := Diagnose(lines, nil)
	if d.Cause != CauseOutOfMemory {
		t.Fatalf("Cause = %q", d.Cause)
	}
	if len(d.Evidence) != 2 || d.Evidence[0] != "first OutOfMemoryError" || d.Evidence[1] != "second OutOfMemoryError" {
		t.Fatalf("Evidence = %+v", d.Evidence)
	}
}

func TestDiagnosePrefersCrashReport(t *testing.T) {
	lines := []Line{makeLine("java.lang.OutOfMemoryError: Java heap space")}
	tail := []string{"Incompatible mod set: ModResolutionException"}
	d := Diagnose(lines, tail)
	if d.Cause != CauseModConflict {
		t.Fatalf("崩溃报告命中应优先，得到 %q", d.Cause)
	}
	if len(d.Evidence) == 0 || d.Evidence[0] != tail[0] {
		t.Fatalf("崩溃报告证据应排在最前: %+v", d.Evidence)
	}
}

func TestScrubReplacesAccessToken(t *testing.T) {
	line := "--accessToken secret-token-123 --username Steve"
	got := Scrub(line, "secret-token-123")
	if got != "--accessToken *** --username Steve" {
		t.Fatalf("Scrub = %q", got)
	}
	if got := Scrub("plain line", "0"); got != "plain line" {
		t.Fatalf("离线令牌不应替换: %q", got)
	}
	if got := Scrub("plain line", ""); got != "plain line" {
		t.Fatalf("空令牌不应替换: %q", got)
	}
}
