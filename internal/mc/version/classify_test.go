package version

import "testing"

func TestClassifyVersionSummary(t *testing.T) {
	cases := []struct {
		name string
		in   Summary
		want Category
	}{
		{"release type", Summary{ID: "1.20.4", Type: "release"}, CategoryRelease},
		{"snapshot", Summary{ID: "24w03a", Type: "snapshot"}, CategorySnapshot},
		{"old alpha", Summary{ID: "a1.2.6", Type: "old_alpha"}, CategoryOld},
		{"old beta", Summary{ID: "b1.7.3", Type: "old_beta"}, CategoryOld},
		{"special type", Summary{ID: "some-special", Type: "special"}, CategoryAprilFools},
		{"snapshot usable as release", Summary{ID: "1.12.2", Type: "snapshot"}, CategoryRelease},
		{"1.2 snapshot stays snapshot", Summary{ID: "1.2", Type: "snapshot"}, CategorySnapshot},
		{"pre snapshot stays snapshot", Summary{ID: "1.17-pre1", Type: "snapshot"}, CategorySnapshot},
		{"combat snapshot stays snapshot", Summary{ID: "1.16_combat-1", Type: "snapshot"}, CategorySnapshot},
		{"known april fools id", Summary{ID: "24w14potato", Type: "snapshot"}, CategoryAprilFools},
		{"april fools by date", Summary{ID: "26w01a", Type: "snapshot", ReleaseTime: "2026-04-01T10:00:00Z"}, CategoryAprilFools},
		{"not april fools date", Summary{ID: "26w01b", Type: "snapshot", ReleaseTime: "2026-04-02T10:00:00Z"}, CategorySnapshot},
	}
	for _, tc := range cases {
		if got := Classify(tc.in); got != tc.want {
			t.Errorf("%s: Classify = %q, want %q", tc.name, got, tc.want)
		}
	}
}
