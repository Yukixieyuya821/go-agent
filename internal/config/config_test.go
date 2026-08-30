package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnvLoadsFileWithoutOverridingProcessEnvironment(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, ".env")
	if err := os.WriteFile(file, []byte("DOTENV_TEST_VALUE=from-file\nDOTENV_ONLY=only-file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENV_FILE", file)
	t.Setenv("DOTENV_TEST_VALUE", "from-process")
	_ = os.Unsetenv("DOTENV_ONLY")
	if err := LoadDotEnv(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("DOTENV_TEST_VALUE"); got != "from-process" {
		t.Fatalf("process environment was overridden: %q", got)
	}
	if got := os.Getenv("DOTENV_ONLY"); got != "only-file" {
		t.Fatalf("dotenv value = %q", got)
	}
}

func TestLoadDotEnvIgnoresMissingFile(t *testing.T) {
	t.Setenv("ENV_FILE", filepath.Join(t.TempDir(), "missing.env"))
	if err := LoadDotEnv(); err != nil {
		t.Fatalf("missing dotenv file returned error: %v", err)
	}
}

func TestLoadDefaultsToReleaseGinMode(t *testing.T) {
	t.Setenv("ENV_FILE", filepath.Join(t.TempDir(), "missing.env"))
	t.Setenv("GIN_MODE", "")
	cfg := Load()
	if cfg.GinMode != "release" {
		t.Fatalf("GinMode = %q", cfg.GinMode)
	}
}
