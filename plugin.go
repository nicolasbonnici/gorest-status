package status

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/nicolasbonnici/gorest/database"
	"github.com/nicolasbonnici/gorest/logger"
	"github.com/nicolasbonnici/gorest/plugin"
)

// defaultHealthCacheTTL bounds how long a database Ping result is reused between
// probes. It defaults short so a transient outage surfaces almost immediately.
const defaultHealthCacheTTL = time.Second

const modulePath = "github.com/nicolasbonnici/gorest-status"

var (
	_ plugin.Plugin           = (*StatusPlugin)(nil)
	_ plugin.EndpointSetup    = (*StatusPlugin)(nil)
	_ plugin.ManifestProvider = (*StatusPlugin)(nil)
)

// StatusPlugin provides a status check endpoint for health monitoring
type StatusPlugin struct {
	db       database.Database
	endpoint string
	scheme   string
	host     string
	port     int

	// healthTTL is the window during which a Ping result is served from cache.
	// A zero value disables caching so every request pings the database.
	healthTTL time.Duration

	healthMu     sync.Mutex
	healthExpiry time.Time
	healthErr    error
}

// NewPlugin creates a new instance with default settings
func NewPlugin() plugin.Plugin {
	return &StatusPlugin{}
}

// Name returns the plugin identifier
func (p *StatusPlugin) Name() string {
	return "status"
}

// Initialize configures the plugin with the provided configuration map
func (p *StatusPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{
		Version: plugin.ModuleVersion(modulePath),
		GoREST:  ">=0.8.0 <0.9.0",
	}
}

// Initialize configures the plugin with the provided configuration map
func (p *StatusPlugin) Initialize(raw map[string]any) error {
	cfg, env, err := plugin.DecodeConfig[Config](raw)
	if err != nil {
		return err
	}
	p.db = env.DB
	p.endpoint = strings.Trim(cfg.Endpoint, "/")
	p.healthTTL = time.Duration(cfg.HealthCacheTTL)
	p.scheme, p.host, p.port = cfg.ServerScheme, cfg.ServerHost, cfg.ServerPort
	return nil
}

// SetupEndpoints registers the status check HTTP endpoint
func (p *StatusPlugin) SetupEndpoints(router fiber.Router) error {
	logger.Log.Debug("Registering status endpoint", "path", "/"+p.endpoint)
	router.Get("/"+p.endpoint, p.statusCheckHandler())

	port := fmt.Sprintf("%d", p.port)

	url := p.scheme + "://" + p.host
	if (p.scheme == "http" && p.port != 80) ||
		(p.scheme == "https" && p.port != 443) {
		url += ":" + port
	}

	logger.Log.Info("Health check available", "url", fmt.Sprintf("%s/%s", url, p.endpoint))

	return nil
}

func (p *StatusPlugin) statusCheckHandler() fiber.Handler {
	return func(c fiber.Ctx) error {
		// Perform status check
		ctx, cancel := context.WithTimeout(c.Context(), 2*time.Second)
		defer cancel()

		if p.db == nil {
			return c.JSON(fiber.Map{
				"status": "healthy",
				"database": fiber.Map{
					"status": "not_configured",
				},
			})
		}

		if err := p.cachedPing(ctx); err != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"status": "unhealthy",
				"database": fiber.Map{
					"status": "down",
					"error":  err.Error(),
				},
			})
		}

		return c.JSON(fiber.Map{
			"status": "healthy",
			"database": fiber.Map{
				"status": "up",
			},
		})
	}
}

// cachedPing returns the most recent database Ping result while it is still
// within healthTTL. The lock is intentionally held across the Ping so a burst
// of probes racing an expired entry collapses into a single round-trip: the
// first goroutine refreshes, the rest observe the fresh entry and return.
func (p *StatusPlugin) cachedPing(ctx context.Context) error {
	p.healthMu.Lock()
	defer p.healthMu.Unlock()

	if p.healthTTL > 0 && time.Now().Before(p.healthExpiry) {
		return p.healthErr
	}

	err := p.db.Ping(ctx)
	if p.healthTTL > 0 {
		p.healthErr = err
		p.healthExpiry = time.Now().Add(p.healthTTL)
	}
	return err
}
