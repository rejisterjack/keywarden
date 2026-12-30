package config

import (
	"encoding/base64"
	"testing"
)

func TestLoadRequiresSecrets(t *testing.T) {
	t.Setenv("KEYWARDEN_DATABASE_URL", "")
	t.Setenv("KEYWARDEN_ADMIN_TOKEN", "")
	t.Setenv("KEYWARDEN_VAULT_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadAcceptsVaultKey(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	t.Setenv("KEYWARDEN_DATABASE_URL", "postgres://localhost/keywarden")
	t.Setenv("KEYWARDEN_ADMIN_TOKEN", "local-dev-admin-token")
	t.Setenv("KEYWARDEN_VAULT_KEY", base64.StdEncoding.EncodeToString(key))
	t.Setenv("KEYWARDEN_DEMO", "1")
	t.Setenv("KEYWARDEN_ALLOW_STDIO", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Demo {
		t.Fatal("demo flag")
	}
	if !cfg.SingleTenant {
		t.Fatal("single tenant should default on")
	}
	if len(cfg.VaultKey) != 32 || cfg.VaultKey[0] != 1 {
		t.Fatalf("key = %v", cfg.VaultKey)
	}
}

func TestRequireDemoWithoutDemoFails(t *testing.T) {
	key := make([]byte, 32)
	t.Setenv("KEYWARDEN_DATABASE_URL", "postgres://localhost/keywarden")
	t.Setenv("KEYWARDEN_ADMIN_TOKEN", "local-dev-admin-token")
	t.Setenv("KEYWARDEN_VAULT_KEY", base64.StdEncoding.EncodeToString(key))
	t.Setenv("KEYWARDEN_DEMO", "")
	t.Setenv("KEYWARDEN_REQUIRE_DEMO", "1")
	if _, err := Load(); err == nil {
		t.Fatal("expected error")
	}
}

func TestDemoRejectsStdio(t *testing.T) {
	key := make([]byte, 32)
	t.Setenv("KEYWARDEN_DATABASE_URL", "postgres://localhost/keywarden")
	t.Setenv("KEYWARDEN_ADMIN_TOKEN", "local-dev-admin-token")
	t.Setenv("KEYWARDEN_VAULT_KEY", base64.StdEncoding.EncodeToString(key))
	t.Setenv("KEYWARDEN_DEMO", "1")
	t.Setenv("KEYWARDEN_REQUIRE_DEMO", "")
	t.Setenv("KEYWARDEN_ALLOW_STDIO", "1")
	if _, err := Load(); err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadRejectsUnsafeSettings(t *testing.T) {
	t.Setenv("KEYWARDEN_DATABASE_URL", "postgres://controller@localhost/keywarden")
	t.Setenv("KEYWARDEN_ADMIN_TOKEN", "temporary-test-value")
	t.Setenv("KEYWARDEN_VAULT_KEY", base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	for _, key := range []string{"DEMO", "SEED", "REQUIRE_DEMO", "ALLOW_STDIO", "DEMO_LOCK", "ORDERS_DSN", "SINGLE_TENANT", "MCP_RPS", "MCP_BURST"} {
		t.Setenv("KEYWARDEN_"+key, "")
	}
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ key, val string }{
		{"MCP_RPS", "NaN"}, {"MCP_RPS", "0"}, {"MCP_RPS", "fast"}, {"MCP_BURST", "+Inf"}, {"MCP_BURST", "0.5"},
		{"SEED", "1"}, {"DEMO_LOCK", "yes"}, {"DEMO_LOCK", "ture"}, {"REQUIRE_DEMO", "enabled"}, {"SINGLE_TENANT", "bad"},
		{"ADMIN_TOKEN", "short"}, {"ADMIN_TOKEN", "local-dev-admin-token"}, {"VAULT_KEY", "QkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkI="},
	} {
		t.Run(tc.key+tc.val, func(t *testing.T) {
			t.Setenv("KEYWARDEN_"+tc.key, tc.val)
			if _, err := Load(); err == nil {
				t.Fatalf("accepted %s", tc.key)
			}
		})
	}
	t.Setenv("KEYWARDEN_DEMO", "1")
	t.Setenv("KEYWARDEN_SEED", "1")
	for _, dsn := range []string{"", "postgres://other@localhost:5432/keywarden?sslmode=disable"} {
		t.Setenv("KEYWARDEN_ORDERS_DSN", dsn)
		if _, err := Load(); err == nil {
			t.Fatal("expected a separate orders database")
		}
	}
	t.Setenv("KEYWARDEN_ORDERS_DSN", "postgres://orders@localhost/orders")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KEYWARDEN_SINGLE_TENANT", "0")
	if _, err := Load(); err == nil {
		t.Fatal("seed needs default organization")
	}
}
