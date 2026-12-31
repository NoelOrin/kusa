package secrets

import "testing"

func TestInjectedValuePreferredOverEnv(t *testing.T) {
	t.Setenv("KUSA_MS_CLIENT_ID", "env-client")
	t.Setenv("KUSA_CURSEFORGE_API_KEY", "env-key")
	oldMS, oldCF := MSClientID, CurseForgeAPIKey
	MSClientID = " injected-client "
	CurseForgeAPIKey = " injected-key "
	defer func() { MSClientID, CurseForgeAPIKey = oldMS, oldCF }()

	if got := MSClientIDValue(); got != "injected-client" {
		t.Fatalf("MSClientIDValue = %q, want injected-client", got)
	}
	if got := CurseForgeAPIKeyValue(); got != "injected-key" {
		t.Fatalf("CurseForgeAPIKeyValue = %q, want injected-key", got)
	}
}

func TestEnvFallbackTrims(t *testing.T) {
	oldMS, oldCF := MSClientID, CurseForgeAPIKey
	MSClientID, CurseForgeAPIKey = "", ""
	defer func() { MSClientID, CurseForgeAPIKey = oldMS, oldCF }()
	t.Setenv("KUSA_MS_CLIENT_ID", "  env-client  ")
	t.Setenv("KUSA_CURSEFORGE_API_KEY", "  env-key  ")

	if got := MSClientIDValue(); got != "env-client" {
		t.Fatalf("MSClientIDValue = %q, want env-client", got)
	}
	if got := CurseForgeAPIKeyValue(); got != "env-key" {
		t.Fatalf("CurseForgeAPIKeyValue = %q, want env-key", got)
	}
}

func TestEmptyWhenNeitherInjectedNorEnv(t *testing.T) {
	oldMS, oldCF := MSClientID, CurseForgeAPIKey
	MSClientID, CurseForgeAPIKey = "", ""
	defer func() { MSClientID, CurseForgeAPIKey = oldMS, oldCF }()
	t.Setenv("KUSA_MS_CLIENT_ID", "")
	t.Setenv("KUSA_CURSEFORGE_API_KEY", "")

	if got := MSClientIDValue(); got != "" {
		t.Fatalf("MSClientIDValue = %q, want empty", got)
	}
	if got := CurseForgeAPIKeyValue(); got != "" {
		t.Fatalf("CurseForgeAPIKeyValue = %q, want empty", got)
	}
}
