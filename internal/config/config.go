package config

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Timezone string `yaml:"timezone"`
	Listen   struct {
		Syslog string `yaml:"syslog"`
		HTTP   string `yaml:"http"`
	} `yaml:"listen"`
	Auth struct {
		PasswordBcrypt string `yaml:"password_bcrypt"`
	} `yaml:"auth"`
	Ingest struct {
		QueueMaxBytes int  `yaml:"queue_max_bytes"`
		QueueMaxCount int  `yaml:"queue_max_count"`
		Workers       int  `yaml:"workers"`
		IsCDN         bool `yaml:"is_cdn"`
	} `yaml:"ingest"`
	SourceAllow []string `yaml:"ingest_source_allow"`
	SlowMs      int      `yaml:"slow_ms"`
	Retention   struct {
		DetailDays int `yaml:"detail_days"`
		MinuteDays int `yaml:"minute_days"`
		HourlyDays int `yaml:"hourly_days"`
		DailyDays  int `yaml:"daily_days"`
	} `yaml:"retention"`
	DataDir string `yaml:"-"`
}

func Default() *Config {
	c := &Config{}
	c.Listen.Syslog = ":5140"
	c.Listen.HTTP = ":8080"
	c.Ingest.QueueMaxBytes = 41943040
	c.Ingest.QueueMaxCount = 20000
	c.Ingest.Workers = 4
	c.Ingest.IsCDN = true
	c.SourceAllow = []string{"172.31.88.0/24"}
	c.SlowMs = 1000
	c.Retention.DetailDays = 31
	c.Retention.MinuteDays = 7
	c.Retention.HourlyDays = 90
	c.Retention.DailyDays = 365
	return c
}

func Load(dataDir string) (*Config, error) {
	path := filepath.Join(dataDir, "config.yaml")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return generate(dataDir, path)
	}
	if err != nil {
		return nil, err
	}
	c := Default()
	if err := yaml.Unmarshal(data, c); err != nil {
		return nil, err
	}
	c.DataDir = dataDir
	return c, nil
}

func generate(dataDir, path string) (*Config, error) {
	c := Default()
	c.DataDir = dataDir
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	plain := base64.RawURLEncoding.EncodeToString(raw)
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	c.Auth.PasswordBcrypt = string(hash)
	out, err := yaml.Marshal(c)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dataDir, "initial_password"), []byte(plain), 0o600); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) Location() (*time.Location, error) {
	tz := c.Timezone
	if tz == "" {
		tz = os.Getenv("TZ")
	}
	if tz == "" {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	return loc, nil
}

// Save 把当前 Config 写回 <DataDir>/config.yaml（改密/改保留策略后持久化）。
func (c *Config) Save() error {
	out, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.DataDir, "config.yaml"), out, 0o644)
}
