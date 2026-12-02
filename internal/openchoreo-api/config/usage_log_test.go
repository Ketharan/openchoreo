// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

package config

import "testing"

func TestUsageLogEnabledByDefault(t *testing.T) {
	if !Defaults().UsageLog.Enabled {
		t.Fatal("usage log must be enabled by default")
	}
}

func TestUsageLogEnvOverride(t *testing.T) {
	t.Setenv("OC_API__USAGE_LOG__ENABLED", "false")
	loader, err := NewLoader("", nil)
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if err := loader.Unmarshal("", &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.UsageLog.Enabled {
		t.Fatal("env override must disable the usage log")
	}
}
