package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadFromDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(mapLookup(nil))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.APIURL != DefaultAPIURL {
		t.Fatalf("APIURL = %q, want %q", cfg.APIURL, DefaultAPIURL)
	}
	if cfg.PollInterval != 5*time.Minute {
		t.Fatalf("PollInterval = %s", cfg.PollInterval)
	}
	if cfg.DashboardAddr != ":8080" {
		t.Fatalf("DashboardAddr = %q", cfg.DashboardAddr)
	}
}

func TestLoadFromOverrides(t *testing.T) {
	t.Parallel()

	cfg, err := LoadFrom(mapLookup(map[string]string{
		"OCTOPUS_API_URL":       "http://127.0.0.1:8080/counts",
		"POLL_INTERVAL":         "1m",
		"DATABASE_PATH":         "/tmp/test.sqlite",
		"HTTP_TIMEOUT":          "2s",
		"USER_AGENT":            "test-agent",
		"TARGET_LOCATION":       "Pool",
		"TARGET_SERVICE_GROUP":  "Sauna",
		"DASHBOARD_LISTEN_ADDR": "127.0.0.1:9090",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.PollInterval != time.Minute || cfg.HTTPTimeout != 2*time.Second {
		t.Fatalf("durations = %s/%s", cfg.PollInterval, cfg.HTTPTimeout)
	}
	if cfg.TargetLocation != "Pool" || cfg.TargetGroup != "Sauna" {
		t.Fatalf("target = %q/%q", cfg.TargetLocation, cfg.TargetGroup)
	}
	if cfg.DashboardAddr != "127.0.0.1:9090" {
		t.Fatalf("DashboardAddr = %q", cfg.DashboardAddr)
	}
}

func TestLoadFromRejectsUnsafeConfiguration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		values  map[string]string
		message string
	}{
		{name: "short interval", values: map[string]string{"POLL_INTERVAL": "59s"}, message: "POLL_INTERVAL"},
		{name: "timeout not shorter", values: map[string]string{"POLL_INTERVAL": "1m", "HTTP_TIMEOUT": "1m"}, message: "HTTP_TIMEOUT"},
		{name: "invalid URL", values: map[string]string{"OCTOPUS_API_URL": "ftp://example.com"}, message: "OCTOPUS_API_URL"},
		{name: "newline user agent", values: map[string]string{"USER_AGENT": "bad\nagent"}, message: "USER_AGENT"},
		{name: "dashboard address without port", values: map[string]string{"DASHBOARD_LISTEN_ADDR": "localhost"}, message: "DASHBOARD_LISTEN_ADDR"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			_, err := LoadFrom(mapLookup(test.values))
			if err == nil || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("LoadFrom() error = %v, want message containing %q", err, test.message)
			}
		})
	}
}

func mapLookup(values map[string]string) LookupEnv {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}
