package main

import (
	"os"
	"strings"
	"testing"
)

func TestLoadEnvironmentAccount(t *testing.T) {
	const password = "fixture-only-long-password"
	for _, test := range []struct {
		name, mode, username, password string
		wantAccount, wantError         bool
	}{
		{name: "disabled", mode: "development"},
		{name: "configured", mode: "development", username: "operator", password: password, wantAccount: true},
		{name: "username only", mode: "development", username: "operator", wantError: true},
		{name: "password only", mode: "development", password: password, wantError: true},
		{name: "empty password", mode: "development", username: "operator", wantError: true},
		{name: "short password", mode: "development", username: "operator", password: "short", wantError: true},
		{name: "production", mode: "production", username: "operator", password: password, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			setOptionalEnv(t, "LABCONTROLLER_USERNAME", test.username)
			setOptionalEnv(t, "LABCONTROLLER_PASSWORD", test.password)
			account, err := loadEnvironmentAccount(test.mode)
			if (account != nil) != test.wantAccount || (err != nil) != test.wantError {
				t.Fatalf("loaded account=%v, error=%v", account != nil, err)
			}
			if err != nil && test.password != "" && strings.Contains(err.Error(), test.password) {
				t.Fatal("configuration error contains the password")
			}
			if test.wantAccount {
				if _, exists := os.LookupEnv("LABCONTROLLER_PASSWORD"); exists {
					t.Fatal("password remains in Go's environment")
				}
			}
		})
	}
}

func TestLoadAssistant(t *testing.T) {
	const key = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	for _, test := range []struct {
		name, mode, key, standIn string
		wantVault, wantError     bool
	}{
		{name: "without a key", mode: "production"},
		{name: "with a key", mode: "production", key: key, wantVault: true},
		{name: "short key", mode: "production", key: "c2hvcnQ=", wantError: true},
		{name: "stand-in", mode: "development", key: key, standIn: "http://127.0.0.1:9", wantVault: true},
		{name: "stand-in in production", mode: "production", key: key, standIn: "http://127.0.0.1:9", wantError: true},
		{name: "stand-in elsewhere", mode: "development", key: key, standIn: "http://example.com", wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			setOptionalEnv(t, "ASSISTANT_ENCRYPTION_KEY", test.key)
			setOptionalEnv(t, "ASSISTANT_TEST_URL", test.standIn)
			options, err := loadAssistant(test.mode)
			if (err != nil) != test.wantError || (err == nil && (options.Vault != nil) != test.wantVault) {
				t.Fatalf("%+v, %v", options, err)
			}
			if _, exists := os.LookupEnv("ASSISTANT_ENCRYPTION_KEY"); err == nil && exists {
				t.Fatal("the key remains in the environment")
			}
		})
	}
}

func setOptionalEnv(t *testing.T, name, value string) {
	t.Helper()
	t.Setenv(name, value)
	if value == "" {
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}
