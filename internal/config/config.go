// Package config loads the VoiGent YAML configuration.
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/voigent/voigent/internal/booking"
	"github.com/voigent/voigent/internal/i18n"
)

// Config is the top-level configuration for one deployment (one business in the MVP).
type Config struct {
	Business booking.Business `yaml:"business"`
	Agent    Agent            `yaml:"agent"`
	Speech   Speech           `yaml:"speech"`
	Server   Server           `yaml:"server"`
}

// Agent configures the receptionist.
type Agent struct {
	Name            string            `yaml:"name"`
	Model           string            `yaml:"model"`
	Effort          string            `yaml:"effort"`
	MaxTokens       int64             `yaml:"max_tokens"`
	EmergencyNumber string            `yaml:"emergency_number"`
	TransferNumber  string            `yaml:"transfer_number"`
	Greeting        map[string]string `yaml:"greeting"` // keyed by language tag (en-IN, ta-IN, hi-IN)
}

// Speech selects the provider.
type Speech struct {
	Provider string `yaml:"provider"` // none | sarvam | sherpa
}

// Server configures HTTP.
type Server struct {
	Addr       string `yaml:"addr"`
	PublicHost string `yaml:"public_host"`
}

// Load reads and validates a config file.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if c.Agent.Name == "" {
		c.Agent.Name = "VoiGent"
	}
	if c.Agent.EmergencyNumber == "" {
		c.Agent.EmergencyNumber = "112"
	}
	if c.Server.Addr == "" {
		c.Server.Addr = ":8080"
	}
	if err := c.Business.Validate(); err != nil {
		return nil, fmt.Errorf("business config: %w", err)
	}
	return &c, nil
}

// Greeting returns the greeting for a language, falling back to English.
func (a Agent) GreetingFor(l i18n.Lang) string {
	if g := a.Greeting[string(l)]; g != "" {
		return g
	}
	return a.Greeting[string(i18n.English)]
}
