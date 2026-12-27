package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	pkg_flags "github.com/ziqing2022/komari-agent/cmd/flags"
)

func TestNormalizeEndpoint(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"www.1570010.xyz", "https://www.1570010.xyz"},
		{"https://www.1570010.xyz/", "https://www.1570010.xyz"},
		{"http://www.1570010.xyz/", "http://www.1570010.xyz"},
		{"wss://www.1570010.xyz/", "https://www.1570010.xyz"},
		{"ws://127.0.0.1:25774/", "http://127.0.0.1:25774"},
		{"127.0.0.1:25774", "http://127.0.0.1:25774"},
		{"localhost:25774", "http://localhost:25774"},
		{"localhost", "http://localhost"},
		{"192.168.1.10", "http://192.168.1.10"},
		{"panel.example.com:8443", "http://panel.example.com:8443"},
		{"panel.example.com:443", "https://panel.example.com:443"},
		{"   ", ""},
	}

	for _, tc := range cases {
		if got := normalizeEndpoint(tc.in); got != tc.want {
			t.Errorf("normalizeEndpoint(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestInitAndSyncEndpointsPersistNormalized(t *testing.T) {
	origFlags := flags
	defer func() { flags = origFlags }()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	flags = &pkg_flags.Config{
		ConfigFile: cfgPath,
		Token:      "test-token",
	}

	fm := &FailoverManager{
		failoverThreshold: 2,
		backoffDuration:   30 * time.Second,
	}

	fm.InitEndpoints("www.1570010.xyz", []string{"www.xuanying.dpdns.org/"})
	if got := fm.GetActiveEndpoint(); got != "https://www.1570010.xyz" {
		t.Fatalf("GetActiveEndpoint() = %q, want https://www.1570010.xyz", got)
	}
	if len(flags.Endpoints) != 2 || flags.Endpoints[0] != "https://www.1570010.xyz" || flags.Endpoints[1] != "https://www.xuanying.dpdns.org" {
		t.Fatalf("unexpected flags.Endpoints after InitEndpoints: %#v", flags.Endpoints)
	}

	// Wait briefly for async saveConfigToFile
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(cfgPath); err == nil {
			var saved pkg_flags.Config
			if err := json.Unmarshal(data, &saved); err == nil && saved.Endpoint == "https://www.1570010.xyz" {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("expected repaired config.json to be persisted: %v", err)
	}
	var saved pkg_flags.Config
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("unmarshal saved config: %v", err)
	}
	if saved.Endpoint != "https://www.1570010.xyz" {
		t.Fatalf("saved.Endpoint = %q, want https://www.1570010.xyz", saved.Endpoint)
	}

	// SyncEndpoints should also normalize scheme-less values
	fm.SyncEndpoints([]string{"backup.1570010.xyz", "https://www.1570010.xyz/"})
	if got := fm.GetActiveEndpoint(); got != "https://backup.1570010.xyz" {
		t.Fatalf("after SyncEndpoints GetActiveEndpoint() = %q, want https://backup.1570010.xyz", got)
	}
}

func TestOnFailureGatewayStatusFailover(t *testing.T) {
	origFlags := flags
	defer func() { flags = origFlags }()
	flags = &pkg_flags.Config{ReconnectInterval: 2}

	fm := &FailoverManager{
		endpoints:         []string{"https://a.example.com", "https://b.example.com"},
		failoverThreshold: 2,
		backoffDuration:   30 * time.Second,
	}

	fm.OnFailure(&httpStatusError{StatusCode: 502})
	if fm.GetActiveEndpoint() != "https://a.example.com" {
		t.Fatalf("should not failover on 1st failure")
	}
	fm.OnFailure(&httpStatusError{StatusCode: 503})
	if got := fm.GetActiveEndpoint(); got != "https://b.example.com" {
		t.Fatalf("expected failover to https://b.example.com on 2nd 502/503, got %q", got)
	}
}
