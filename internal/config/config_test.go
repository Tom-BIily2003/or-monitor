package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultValues(t *testing.T) {
	c := Default()
	if c.Listen.Syslog != ":5140" || c.Listen.HTTP != ":8080" {
		t.Fatalf("unexpected listen: %+v", c.Listen)
	}
	if c.Ingest.QueueMaxBytes != 41943040 || c.Ingest.QueueMaxCount != 20000 || c.Ingest.Workers != 4 {
		t.Fatalf("unexpected ingest: %+v", c.Ingest)
	}
	if c.SlowMs != 1000 {
		t.Fatalf("unexpected slow_ms: %d", c.SlowMs)
	}
}

func TestLoadGeneratesConfigAndPassword(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); err != nil {
		t.Fatalf("config.yaml not created: %v", err)
	}
	pw, err := os.ReadFile(filepath.Join(dir, "initial_password"))
	if err != nil {
		t.Fatalf("initial_password not created: %v", err)
	}
	if len(pw) < 12 {
		t.Fatalf("password too short: %q", pw)
	}
	if c.Auth.PasswordBcrypt == "" {
		t.Fatal("bcrypt hash not set")
	}
	// 二次加载不重新生成密码
	c2, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c2.Auth.PasswordBcrypt != c.Auth.PasswordBcrypt {
		t.Fatal("password regenerated on reload")
	}
}

func TestLocationDefaultsUTC(t *testing.T) {
	c := Default()
	c.Timezone = ""
	t.Setenv("TZ", "")
	loc, err := c.Location()
	if err != nil {
		t.Fatal(err)
	}
	if loc.String() != "UTC" {
		t.Fatalf("expected UTC, got %s", loc)
	}
}
