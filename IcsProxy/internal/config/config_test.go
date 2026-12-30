package config

import (
	"strings"
	"testing"
	"time"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string {
		return m[k]
	}
}

func TestLoadFromDefaults(t *testing.T) {
	cfg, err := LoadFrom(envMap(map[string]string{
		"TRELLO_ICS_URL":    "https://trello.example/feed.ics",
		"SCHULNETZ_ICS_URL": "https://schulnetz.example/feed.ics",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.TrelloICSURL != "https://trello.example/feed.ics" {
		t.Errorf("TrelloICSURL = %q, want %q", cfg.TrelloICSURL, "https://trello.example/feed.ics")
	}
	if cfg.SchulnetzICSURL != "https://schulnetz.example/feed.ics" {
		t.Errorf("SchulnetzICSURL = %q, want %q", cfg.SchulnetzICSURL, "https://schulnetz.example/feed.ics")
	}
	if cfg.TZ != DefaultTZ {
		t.Errorf("TZ = %q, want %q", cfg.TZ, DefaultTZ)
	}
	if cfg.Location == nil || cfg.Location.String() != DefaultTZ {
		t.Errorf("Location = %v, want %q", cfg.Location, DefaultTZ)
	}
	if cfg.Port != DefaultPort {
		t.Errorf("Port = %q, want %q", cfg.Port, DefaultPort)
	}
	if cfg.CacheTTL != DefaultCacheTTL {
		t.Errorf("CacheTTL = %v, want %v", cfg.CacheTTL, DefaultCacheTTL)
	}
	if cfg.UpstreamTimeout != DefaultUpstreamTimeout {
		t.Errorf("UpstreamTimeout = %v, want %v", cfg.UpstreamTimeout, DefaultUpstreamTimeout)
	}
}

func TestLoadFromCustomValues(t *testing.T) {
	cfg, err := LoadFrom(envMap(map[string]string{
		"TRELLO_ICS_URL":    "  http://mock:8008/trello.ics  ",
		"SCHULNETZ_ICS_URL": "http://mock:8008/schulnetz.ics",
		"TZ":                "UTC",
		"PORT":              "9099",
		"CACHE_TTL":         "5m30s",
		"UPSTREAM_TIMEOUT":  "4s",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.TrelloICSURL != "http://mock:8008/trello.ics" {
		t.Errorf("TrelloICSURL = %q", cfg.TrelloICSURL)
	}
	if cfg.TZ != "UTC" || cfg.Location.String() != "UTC" {
		t.Errorf("TZ/Location = %q / %v", cfg.TZ, cfg.Location)
	}
	if cfg.Port != "9099" {
		t.Errorf("Port = %q, want 9099", cfg.Port)
	}
	if cfg.CacheTTL != 5*time.Minute+30*time.Second {
		t.Errorf("CacheTTL = %v, want 5m30s", cfg.CacheTTL)
	}
	if cfg.UpstreamTimeout != 4*time.Second {
		t.Errorf("UpstreamTimeout = %v, want 4s", cfg.UpstreamTimeout)
	}
}

func TestLoadFromValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantSub string
	}{
		{
			name: "missing trello url",
			env: map[string]string{
				"SCHULNETZ_ICS_URL": "https://schulnetz.example/feed.ics",
			},
			wantSub: "TRELLO_ICS_URL is required",
		},
		{
			name: "missing schulnetz url",
			env: map[string]string{
				"TRELLO_ICS_URL": "https://trello.example/feed.ics",
			},
			wantSub: "SCHULNETZ_ICS_URL is required",
		},
		{
			name: "bad url scheme",
			env: map[string]string{
				"TRELLO_ICS_URL":    "ftp://trello.example/feed.ics",
				"SCHULNETZ_ICS_URL": "https://schulnetz.example/feed.ics",
			},
			wantSub: "invalid TRELLO_ICS_URL",
		},
		{
			name: "invalid timezone",
			env: map[string]string{
				"TRELLO_ICS_URL":    "https://trello.example/feed.ics",
				"SCHULNETZ_ICS_URL": "https://schulnetz.example/feed.ics",
				"TZ":                "Mars/Olympus_Mons",
			},
			wantSub: "invalid TZ",
		},
		{
			name: "invalid port non-numeric",
			env: map[string]string{
				"TRELLO_ICS_URL":    "https://trello.example/feed.ics",
				"SCHULNETZ_ICS_URL": "https://schulnetz.example/feed.ics",
				"PORT":              "abc",
			},
			wantSub: "invalid PORT",
		},
		{
			name: "invalid port out of range",
			env: map[string]string{
				"TRELLO_ICS_URL":    "https://trello.example/feed.ics",
				"SCHULNETZ_ICS_URL": "https://schulnetz.example/feed.ics",
				"PORT":              "70000",
			},
			wantSub: "invalid PORT",
		},
		{
			name: "invalid cache ttl zero",
			env: map[string]string{
				"TRELLO_ICS_URL":    "https://trello.example/feed.ics",
				"SCHULNETZ_ICS_URL": "https://schulnetz.example/feed.ics",
				"CACHE_TTL":         "0s",
			},
			wantSub: "invalid CACHE_TTL",
		},
		{
			name: "invalid upstream timeout negative",
			env: map[string]string{
				"TRELLO_ICS_URL":    "https://trello.example/feed.ics",
				"SCHULNETZ_ICS_URL": "https://schulnetz.example/feed.ics",
				"UPSTREAM_TIMEOUT":  "-5s",
			},
			wantSub: "invalid UPSTREAM_TIMEOUT",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadFrom(envMap(tc.env))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantSub)
			}
		})
	}
}
