package status

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Config is the status plugin's YAML block plus the server keys the loader
// injects.
type Config struct {
	Endpoint string `json:"endpoint"`
	// HealthCacheTTL is a duration string ("2s", "500ms"); "0s" pings on
	// every request.
	HealthCacheTTL Duration `json:"health_cache_ttl"`
	ServerScheme   string   `json:"server_scheme"`
	ServerHost     string   `json:"server_host"`
	ServerPort     int      `json:"server_port"`
}

func (c *Config) SetDefaults() {
	*c = Config{
		Endpoint:       "status",
		HealthCacheTTL: Duration(defaultHealthCacheTTL),
		ServerScheme:   "http",
		ServerHost:     "localhost",
		ServerPort:     8000,
	}
}

func (c *Config) Validate() error {
	if c.HealthCacheTTL < 0 {
		return errors.New("health_cache_ttl cannot be negative")
	}
	if strings.Trim(c.Endpoint, "/") == "" {
		return errors.New("endpoint cannot be empty")
	}
	return nil
}

// Duration decodes from a Go duration string, or from a number of
// nanoseconds, which is what a time.Duration set in code encodes to.
type Duration time.Duration

func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		v, err := time.ParseDuration(s)
		if err != nil {
			return fmt.Errorf("health_cache_ttl: %w", err)
		}
		*d = Duration(v)
		return nil
	}
	var n int64
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("health_cache_ttl must be a duration string such as \"2s\"")
	}
	*d = Duration(n)
	return nil
}
