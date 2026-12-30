package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultTZ              = "Europe/Zurich"
	DefaultPort            = "8080"
	DefaultCacheTTL        = 10 * time.Minute
	DefaultUpstreamTimeout = 10 * time.Second
)

// Config holds the runtime configuration for IcsProxy.
type Config struct {
	TrelloICSURL    string
	SchulnetzICSURL string
	TZ              string
	Location        *time.Location
	Port            string
	CacheTTL        time.Duration
	UpstreamTimeout time.Duration
}

// Load reads and validates configuration from process environment variables.
func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom reads and validates configuration using the supplied lookup function.
func LoadFrom(getenv func(string) string) (Config, error) {
	var errs []error

	trelloURL := strings.TrimSpace(getenv("TRELLO_ICS_URL"))
	if err := validateFeedURL("TRELLO_ICS_URL", trelloURL); err != nil {
		errs = append(errs, err)
	}

	schulnetzURL := strings.TrimSpace(getenv("SCHULNETZ_ICS_URL"))
	if err := validateFeedURL("SCHULNETZ_ICS_URL", schulnetzURL); err != nil {
		errs = append(errs, err)
	}

	tzName := strings.TrimSpace(getenv("TZ"))
	if tzName == "" {
		tzName = DefaultTZ
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		errs = append(errs, fmt.Errorf("invalid TZ %q: %w", tzName, err))
	}

	port := strings.TrimSpace(getenv("PORT"))
	if port == "" {
		port = DefaultPort
	} else {
		p, err := strconv.Atoi(port)
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("invalid PORT %q: must be an integer between 1 and 65535", port))
		}
	}

	cacheTTL := DefaultCacheTTL
	if raw := strings.TrimSpace(getenv("CACHE_TTL")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("invalid CACHE_TTL %q: must be a positive Go duration (e.g. 10m)", raw))
		} else {
			cacheTTL = d
		}
	}

	upstreamTimeout := DefaultUpstreamTimeout
	if raw := strings.TrimSpace(getenv("UPSTREAM_TIMEOUT")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("invalid UPSTREAM_TIMEOUT %q: must be a positive Go duration (e.g. 10s)", raw))
		} else {
			upstreamTimeout = d
		}
	}

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}

	return Config{
		TrelloICSURL:    trelloURL,
		SchulnetzICSURL: schulnetzURL,
		TZ:              tzName,
		Location:        loc,
		Port:            port,
		CacheTTL:        cacheTTL,
		UpstreamTimeout: upstreamTimeout,
	}, nil
}

func validateFeedURL(name, raw string) error {
	if raw == "" {
		return fmt.Errorf("%s is required", name)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("invalid %s: must be a valid http or https URL", name)
	}
	return nil
}
