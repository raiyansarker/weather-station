package config

import (
	"strings"
	"testing"
)

// loadWithEnv runs Load against a minimal valid environment, with extra
// variables applied on top.
func loadWithEnv(t *testing.T, extra map[string]string) (*Config, error) {
	t.Helper()
	t.Setenv("ADMIN_MASTER_PASSWORD", "master-key")
	t.Setenv("STATION_TZ", "UTC")
	t.Setenv("ENV_FILE", "/nonexistent/.env") // ignore any local .env
	t.Setenv("INGEST_REQUIRE_AUTH", "")
	for k, v := range extra {
		t.Setenv(k, v)
	}
	return Load()
}

// TestIngestAuthDefaultsToRelaxed pins the default: unset means ingest needs no
// signature, which is the whole point of the relaxed backend.
func TestIngestAuthDefaultsToRelaxed(t *testing.T) {
	cfg, err := loadWithEnv(t, nil)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Ingest.RequireAuth {
		t.Fatal("expected INGEST_REQUIRE_AUTH to default to false")
	}
}

func TestIngestAuthCanBeTurnedOn(t *testing.T) {
	cfg, err := loadWithEnv(t, map[string]string{"INGEST_REQUIRE_AUTH": "true"})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.Ingest.RequireAuth {
		t.Fatal("expected INGEST_REQUIRE_AUTH=true to enable signature checks")
	}
}

// TestIngestAuthRejectsGarbage makes a typo a startup error instead of a
// silently relaxed (or silently strict) ingest.
func TestIngestAuthRejectsGarbage(t *testing.T) {
	_, err := loadWithEnv(t, map[string]string{"INGEST_REQUIRE_AUTH": "nope"})
	if err == nil {
		t.Fatal("expected an error for a non-boolean INGEST_REQUIRE_AUTH")
	}
	if !strings.Contains(err.Error(), "INGEST_REQUIRE_AUTH") {
		t.Fatalf("error should name the variable, got %v", err)
	}
}
