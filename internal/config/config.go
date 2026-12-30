package config

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Config is the process configuration. Secrets come from the environment,
// never from the database URL's query string in logs.
type Config struct {
	DatabaseURL  string
	AdminToken   string
	VaultKey     []byte
	HTTPAddr     string
	Demo         bool
	RequireDemo  bool
	AllowStdio   bool
	TrustProxy   bool
	MCPRate      float64
	MCPBurst     float64
	FixtureURL   string
	PublicURL    string
	Seed         bool
	DemoLock     bool
	OrdersDSN    string
	SingleTenant bool
}

// Load reads configuration from the environment. A local .env file fills in
// keys that are not already set.
func Load() (Config, error) {
	loadDotEnv()
	cfg := Config{
		DatabaseURL:  strings.TrimSpace(os.Getenv("KEYWARDEN_DATABASE_URL")),
		AdminToken:   strings.TrimSpace(os.Getenv("KEYWARDEN_ADMIN_TOKEN")),
		HTTPAddr:     listenAddr(),
		OrdersDSN:    strings.TrimSpace(os.Getenv("KEYWARDEN_ORDERS_DSN")),
		SingleTenant: true,
		MCPRate:      30,
		MCPBurst:     60,
	}
	for key, dest := range map[string]*bool{
		"KEYWARDEN_DEMO":          &cfg.Demo,
		"KEYWARDEN_REQUIRE_DEMO":  &cfg.RequireDemo,
		"KEYWARDEN_ALLOW_STDIO":   &cfg.AllowStdio,
		"KEYWARDEN_TRUST_PROXY":   &cfg.TrustProxy,
		"KEYWARDEN_SEED":          &cfg.Seed,
		"KEYWARDEN_DEMO_LOCK":     &cfg.DemoLock,
		"KEYWARDEN_SINGLE_TENANT": &cfg.SingleTenant,
	} {
		switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
		case "":
		case "1", "yes", "true", "on":
			*dest = true
		case "0", "no", "false", "off":
			*dest = false
		default:
			return Config{}, fmt.Errorf("%s requires a boolean", key)
		}
	}
	for key, dest := range map[string]*float64{"KEYWARDEN_MCP_RPS": &cfg.MCPRate,
		"KEYWARDEN_MCP_BURST": &cfg.MCPBurst} {
		if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
				return Config{}, fmt.Errorf("%s requires a finite positive number", key)
			}
			*dest = v
		}
	}
	cfg.PublicURL = strings.TrimRight(envDefault("KEYWARDEN_PUBLIC_URL", defaultPublicURL(cfg.HTTPAddr)), "/")
	if v := strings.TrimSpace(os.Getenv("KEYWARDEN_FIXTURE_URL")); v != "" {
		cfg.FixtureURL = strings.TrimRight(v, "/")
	} else if port := strings.TrimSpace(os.Getenv("PORT")); port != "" && strings.TrimSpace(os.Getenv("KEYWARDEN_HTTP_ADDR")) == "" {
		cfg.FixtureURL = "http://127.0.0.1:" + port + "/demo/mcp"
	} else {
		cfg.FixtureURL = cfg.PublicURL + "/demo/mcp"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("KEYWARDEN_DATABASE_URL is required")
	}
	if len(cfg.AdminToken) < 16 {
		return Config{}, fmt.Errorf("KEYWARDEN_ADMIN_TOKEN must be at least 16 characters")
	}
	key, err := decodeKey(strings.TrimSpace(os.Getenv("KEYWARDEN_VAULT_KEY")))
	if err != nil {
		return Config{}, err
	}
	cfg.VaultKey = key
	if cfg.RequireDemo && !cfg.Demo {
		return Config{}, fmt.Errorf("KEYWARDEN_REQUIRE_DEMO is set but KEYWARDEN_DEMO is not")
	}
	if cfg.Demo && cfg.AllowStdio {
		return Config{}, fmt.Errorf("stdio tools are disabled in demo mode")
	}
	if cfg.DemoLock && !cfg.Demo {
		return Config{}, fmt.Errorf("KEYWARDEN_DEMO_LOCK requires KEYWARDEN_DEMO")
	}
	if cfg.MCPBurst < 1 {
		return Config{}, fmt.Errorf("KEYWARDEN_MCP_BURST must be at least one")
	}
	if !cfg.Demo || cfg.RequireDemo || cfg.DemoLock {
		if cfg.AdminToken == "local-dev-admin-token" || bytes.Equal(cfg.VaultKey, bytes.Repeat([]byte{'B'}, 32)) {
			return Config{}, fmt.Errorf("replace the local demo admin token and vault key before deployment")
		}
	}
	if cfg.Seed {
		if err := cfg.ValidateSeed(); err != nil {
			return Config{}, err
		}
	} else if cfg.Demo && cfg.OrdersDSN != "" {
		if err := cfg.checkOrders(); err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
}

func decodeKey(encoded string) ([]byte, error) {
	if encoded == "" {
		return nil, fmt.Errorf("KEYWARDEN_VAULT_KEY is required")
	}
	var key []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding} {
		key, err = enc.DecodeString(encoded)
		if err == nil {
			break
		}
	}
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("KEYWARDEN_VAULT_KEY must be 32 bytes, base64-encoded")
	}
	return key, nil
}

func envDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func listenAddr() string {
	if v := strings.TrimSpace(os.Getenv("KEYWARDEN_HTTP_ADDR")); v != "" {
		return v
	}
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		return "0.0.0.0:" + port
	}
	return ":8080"
}

func defaultPublicURL(addr string) string {
	addr = strings.TrimSpace(addr)
	if strings.HasPrefix(addr, ":") {
		return "http://127.0.0.1" + addr
	}
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return strings.TrimRight(addr, "/")
	}
	return "http://" + addr
}

func loadDotEnv() {
	f, err := os.Open(".env")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		_ = os.Setenv(key, val)
	}
}

// ValidateSeed is shared by automatic seeding and the standalone seed command.
func (c Config) ValidateSeed() error {
	if !c.Demo || !c.SingleTenant {
		return fmt.Errorf("seeding requires a single-tenant demo")
	}
	return c.checkOrders()
}

func (c Config) checkOrders() error {
	if c.OrdersDSN == "" {
		return fmt.Errorf("KEYWARDEN_ORDERS_DSN is required to seed the orders tool")
	}
	control, err := pgx.ParseConfig(c.DatabaseURL)
	if err != nil {
		return fmt.Errorf("invalid KEYWARDEN_DATABASE_URL")
	}
	orders, err := pgx.ParseConfig(c.OrdersDSN)
	if err != nil {
		return fmt.Errorf("invalid KEYWARDEN_ORDERS_DSN")
	}
	if control.Database == orders.Database && control.Host == orders.Host && control.Port == orders.Port {
		return fmt.Errorf("the demo orders database must be separate from the control database")
	}
	return nil
}
