package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	c, _ := Load(dir)
	c.Auth.PasswordBcrypt = "$2a$newhash"
	c.Retention.MinuteDays = 14
	c.Retention.DetailDays = 45
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); err != nil {
		t.Fatal(err)
	}
	c2, _ := Load(dir)
	if c2.Auth.PasswordBcrypt != "$2a$newhash" || c2.Retention.MinuteDays != 14 || c2.Retention.DetailDays != 45 {
		t.Fatalf("save/reload mismatch: %+v", c2.Retention)
	}
}
