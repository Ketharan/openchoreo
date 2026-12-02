// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

package config

import coreconfig "github.com/openchoreo/openchoreo/internal/config"

// UsageLogConfig controls the USAGE-LOG line written for each authenticated request.
type UsageLogConfig struct {
	Enabled bool `koanf:"enabled"`
}

func UsageLogDefaults() UsageLogConfig {
	return UsageLogConfig{Enabled: true}
}

func (c *UsageLogConfig) Validate(*coreconfig.Path) coreconfig.ValidationErrors {
	return nil
}
