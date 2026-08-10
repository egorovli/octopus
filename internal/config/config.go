package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	DefaultAPIURL         = "https://api.octopus.suchylas.pl:8443/BxNetRest/rest/people/license/amount"
	DefaultPollInterval   = 5 * time.Minute
	DefaultDatabasePath   = "/data/octopus.sqlite"
	DefaultHTTPTimeout    = 5 * time.Second
	DefaultUserAgent      = "octopus-occupancy-collector/dev (private use)"
	DefaultTargetLocation = "GOS Suchy Las"
	DefaultTargetGroup    = "BASEN"
	DefaultDashboardAddr  = ":8080"
	MinimumPollInterval   = time.Minute
	MaximumPollInterval   = 24 * time.Hour
)

type Config struct {
	APIURL         string
	PollInterval   time.Duration
	DatabasePath   string
	HTTPTimeout    time.Duration
	UserAgent      string
	TargetLocation string
	TargetGroup    string
	DashboardAddr  string
}

type LookupEnv func(string) (string, bool)

func Load() (Config, error) {
	return LoadFrom(os.LookupEnv)
}

func LoadFrom(lookup LookupEnv) (Config, error) {
	cfg := Config{
		APIURL:         valueOrDefault(lookup, "OCTOPUS_API_URL", DefaultAPIURL),
		DatabasePath:   valueOrDefault(lookup, "DATABASE_PATH", DefaultDatabasePath),
		UserAgent:      valueOrDefault(lookup, "USER_AGENT", DefaultUserAgent),
		TargetLocation: valueOrDefault(lookup, "TARGET_LOCATION", DefaultTargetLocation),
		TargetGroup:    valueOrDefault(lookup, "TARGET_SERVICE_GROUP", DefaultTargetGroup),
		DashboardAddr:  valueOrDefault(lookup, "DASHBOARD_LISTEN_ADDR", DefaultDashboardAddr),
	}

	var err error
	cfg.PollInterval, err = durationOrDefault(lookup, "POLL_INTERVAL", DefaultPollInterval)
	if err != nil {
		return Config{}, err
	}
	cfg.HTTPTimeout, err = durationOrDefault(lookup, "HTTP_TIMEOUT", DefaultHTTPTimeout)
	if err != nil {
		return Config{}, err
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	parsed, err := url.Parse(c.APIURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("OCTOPUS_API_URL must be an absolute HTTP(S) URL")
	}
	if c.PollInterval < MinimumPollInterval || c.PollInterval > MaximumPollInterval {
		return fmt.Errorf("POLL_INTERVAL must be between %s and %s", MinimumPollInterval, MaximumPollInterval)
	}
	if c.HTTPTimeout <= 0 || c.HTTPTimeout >= c.PollInterval {
		return fmt.Errorf("HTTP_TIMEOUT must be positive and shorter than POLL_INTERVAL")
	}
	if strings.TrimSpace(c.DatabasePath) == "" {
		return fmt.Errorf("DATABASE_PATH must not be empty")
	}
	if strings.TrimSpace(c.UserAgent) == "" || strings.ContainsAny(c.UserAgent, "\r\n") {
		return fmt.Errorf("USER_AGENT must be non-empty and contain no newlines")
	}
	if strings.TrimSpace(c.TargetLocation) == "" {
		return fmt.Errorf("TARGET_LOCATION must not be empty")
	}
	if strings.TrimSpace(c.TargetGroup) == "" {
		return fmt.Errorf("TARGET_SERVICE_GROUP must not be empty")
	}
	host, port, err := net.SplitHostPort(c.DashboardAddr)
	if err != nil || port == "" || strings.ContainsAny(host, "\r\n") {
		return fmt.Errorf("DASHBOARD_LISTEN_ADDR must be a valid host:port address")
	}
	return nil
}

func valueOrDefault(lookup LookupEnv, key, fallback string) string {
	if value, ok := lookup(key); ok {
		return value
	}
	return fallback
}

func durationOrDefault(lookup LookupEnv, key string, fallback time.Duration) (time.Duration, error) {
	value, ok := lookup(key)
	if !ok {
		return fallback, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a Go duration: %w", key, err)
	}
	return duration, nil
}
