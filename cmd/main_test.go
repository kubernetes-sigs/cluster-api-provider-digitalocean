/*
Copyright 2026 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"crypto/tls"
	"io"
	"testing"

	"github.com/spf13/pflag"
	"sigs.k8s.io/cluster-api/util/flags"
)

func TestResolveHealthProbeBindAddress(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "defaults use the health probe bind address",
			want: ":8081",
		},
		{
			name: "health-probe-bind-address is used",
			args: []string{"--health-probe-bind-address=:7070"},
			want: ":7070",
		},
		{
			name: "deprecated health-addr alone is honored",
			args: []string{"--health-addr=:9440"},
			want: ":9440",
		},
		{
			name: "health-probe-bind-address wins over health-addr",
			args: []string{"--health-addr=:9440", "--health-probe-bind-address=:7070"},
			want: ":7070",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
			fs.SetOutput(io.Discard)
			initFlags(fs)
			if err := fs.Parse(tt.args); err != nil {
				t.Fatalf("parse flags: %v", err)
			}
			if got := resolveHealthProbeBindAddress(fs); got != tt.want {
				t.Errorf("resolveHealthProbeBindAddress() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWebhookPortFlag(t *testing.T) {
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	initFlags(fs)

	if err := fs.Parse(nil); err != nil {
		t.Fatalf("parse flags: %v", err)
	}
	if webhookPort != 9443 {
		t.Errorf("default webhook port = %d, want 9443", webhookPort)
	}

	if err := fs.Parse([]string{"--webhook-port=10443"}); err != nil {
		t.Fatalf("parse flags: %v", err)
	}
	if webhookPort != 10443 {
		t.Errorf("webhook port = %d, want 10443", webhookPort)
	}
}

func TestResolveManagerOptions(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantAddress  string
		wantInsecure bool
	}{
		{
			name:        "defaults serve diagnostics securely on :8443",
			wantAddress: ":8443",
		},
		{
			name:        "diagnostics-address is used",
			args:        []string{"--diagnostics-address=:9090"},
			wantAddress: ":9090",
		},
		{
			name:        "deprecated metrics-bind-address alone is honored",
			args:        []string{"--metrics-bind-address=:8080"},
			wantAddress: ":8080",
		},
		{
			name:        "diagnostics-address wins over metrics-bind-address",
			args:        []string{"--metrics-bind-address=:8080", "--diagnostics-address=:9090"},
			wantAddress: ":9090",
		},
		{
			name:         "insecure-diagnostics is used",
			args:         []string{"--insecure-diagnostics"},
			wantAddress:  ":8443",
			wantInsecure: true,
		},
		{
			name:         "deprecated metrics-secure=false alone is honored",
			args:         []string{"--metrics-secure=false"},
			wantAddress:  ":8443",
			wantInsecure: true,
		},
		{
			name:        "insecure-diagnostics wins over metrics-secure",
			args:        []string{"--metrics-secure=false", "--insecure-diagnostics=false"},
			wantAddress: ":8443",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
			fs.SetOutput(io.Discard)
			initFlags(fs)
			if err := fs.Parse(tt.args); err != nil {
				t.Fatalf("parse flags: %v", err)
			}
			got := resolveManagerOptions(fs)
			if got.DiagnosticsAddress != tt.wantAddress {
				t.Errorf("DiagnosticsAddress = %q, want %q", got.DiagnosticsAddress, tt.wantAddress)
			}
			if got.InsecureDiagnostics != tt.wantInsecure {
				t.Errorf("InsecureDiagnostics = %v, want %v", got.InsecureDiagnostics, tt.wantInsecure)
			}
		})
	}
}

func TestTLSAndWatchFilterFlags(t *testing.T) {
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	initFlags(fs)
	if err := fs.Parse([]string{"--watch-filter=team-a", "--tls-min-version=VersionTLS13"}); err != nil {
		t.Fatalf("parse flags: %v", err)
	}
	if watchFilterValue != "team-a" {
		t.Errorf("watch filter = %q, want %q", watchFilterValue, "team-a")
	}

	tlsOptions, metricsOptions, err := flags.GetManagerOptions(resolveManagerOptions(fs))
	if err != nil {
		t.Fatalf("GetManagerOptions() error = %v", err)
	}
	cfg := &tls.Config{}
	for _, opt := range tlsOptions {
		opt(cfg)
	}
	if cfg.MinVersion != tls.VersionTLS13 {
		t.Errorf("TLS min version = %x, want %x", cfg.MinVersion, tls.VersionTLS13)
	}
	if !metricsOptions.SecureServing || metricsOptions.FilterProvider == nil {
		t.Errorf("expected secure diagnostics with authn/authz, got SecureServing=%v FilterProvider set=%v", metricsOptions.SecureServing, metricsOptions.FilterProvider != nil)
	}

	if err := fs.Parse([]string{"--tls-min-version=TLS9"}); err != nil {
		t.Fatalf("parse flags: %v", err)
	}
	if _, _, err := flags.GetManagerOptions(resolveManagerOptions(fs)); err == nil {
		t.Error("expected an error for an invalid --tls-min-version")
	}
}
