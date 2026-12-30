package launch

import "testing"

func TestStageDetectorAdvancesInOrder(t *testing.T) {
	d := &StageDetector{}
	steps := []struct {
		line string
		want string
	}{
		{"[12:00:00] [main/INFO]: boot", StageLogSeen},
		{"[12:00:01] [main/INFO]: Setting user: Steve", StageUserSet},
		{"[12:00:02] [Render thread/INFO]: LWJGL Version: 3.3.3", StageLwjgl},
		{"[12:00:03] [Render thread/INFO]: OpenAL initialized on device", StageOpenAL},
		{"[12:00:04] [Render thread/INFO]: Created: 1234 textures-atlas", StageTextures},
		{"[12:00:05] [Render thread/INFO]: Created: 42 textures-atlas", ""},
	}
	for i, step := range steps {
		if got := d.Feed(step.line); got != step.want {
			t.Fatalf("step %d: Feed(%q) = %q, want %q", i, step.line, got, step.want)
		}
	}
}

func TestStageDetectorIsMonotonicAndCanSkip(t *testing.T) {
	d := &StageDetector{}
	if got := d.Feed("OpenAL initialized"); got != StageLogSeen {
		t.Fatalf("首行应只推进到 log_seen，得到 %q", got)
	}
	if got := d.Feed("LWJGL Version: 3.3"); got != StageLwjgl {
		t.Fatalf("缺少用户设置行时可直接推进到 lwjgl，得到 %q", got)
	}
	if got := d.Feed("Setting user: Alex"); got != "" {
		t.Fatalf("已推进到 lwjgl 后不应回退到 user_set，得到 %q", got)
	}
	if got := d.Feed("Starting up SoundSystem"); got != StageOpenAL {
		t.Fatalf("应推进到 openal，得到 %q", got)
	}
	if got := d.Feed("Found animation info"); got != StageTextures {
		t.Fatalf("应推进到 textures，得到 %q", got)
	}
}
