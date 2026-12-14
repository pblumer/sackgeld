package config

import "testing"

func TestLoad(t *testing.T) {
	t.Setenv("SACKGELD_DATABASE_URL", "postgres://x")
	t.Setenv("SACKGELD_BASE_URL", "https://sackgeld.example.ch/ignored")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.RPID() != "sackgeld.example.ch" || c.Origin() != "https://sackgeld.example.ch" || !c.Secure() || !c.Production() {
		t.Fatalf("%+v", c)
	}
	t.Setenv("SACKGELD_DEMO_MODE", "true")
	if _, err := Load(); err == nil {
		t.Fatal("demo mode must be refused in production")
	}
	t.Setenv("SACKGELD_ENV", "development")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SACKGELD_ENV", "production")
	t.Setenv("SACKGELD_DEMO_MODE", "false")
	t.Setenv("SACKGELD_BASE_URL", "http://sackgeld.example.ch")
	if _, err := Load(); err == nil {
		t.Fatal("plain http must be refused in production")
	}
	t.Setenv("SACKGELD_BASE_URL", "https://x.ch")
	t.Setenv("SACKGELD_DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("database url required")
	}
}
