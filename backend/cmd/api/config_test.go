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

func setOptionalEnv(t *testing.T, name, value string) {
	t.Helper()
	t.Setenv(name, value)
	if value == "" {
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}
