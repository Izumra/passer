package config

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/teris-io/shortid"
)

const configPath = "client_config.json"

type ClientConfig struct {
	ServerAddress string `json:"server_address"`
	MachineID     string `json:"machine_id"`
}

func LoadOrCreateConfig() (ClientConfig, error) {
	cfg := ClientConfig{
		ServerAddress: "localhost:5001",
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return ClientConfig{}, err
		}

		id, _ := shortid.Generate()
		cfg.MachineID = id
		if err := saveConfig(cfg); err != nil {
			return ClientConfig{}, err
		}
		return cfg, nil
	}

	if err := json.Unmarshal(data, &cfg); err != nil {
		return ClientConfig{}, err
	}

	changed := false
	if cfg.ServerAddress == "" {
		cfg.ServerAddress = "localhost:5001"
		changed = true
	}
	if cfg.MachineID == "" {
		id, _ := shortid.Generate()
		cfg.MachineID = id
		changed = true
	}
	if changed {
		if err := saveConfig(cfg); err != nil {
			return ClientConfig{}, err
		}
	}

	return cfg, nil
}

func saveConfig(cfg ClientConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath, data, 0o600)
}
