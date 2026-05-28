package common

import (
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Redis    RedisConfig    `yaml:"redis"`
	Template TemplateConfig `yaml:"template"`
	Cache    CacheConfig    `yaml:"cache"`
}

type ServerConfig struct {
	Port string `yaml:"port"`
	Mode string `yaml:"mode"`
}

type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type TemplateConfig struct {
	BasePath string `yaml:"base_path"`
}

type CacheConfig struct {
	Enabled        bool `yaml:"enabled"`
	TTLSeconds     int  `yaml:"ttl_seconds"`
	MaxCacheSizeMB int  `yaml:"max_cache_size_mb"`
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	return &config, nil
}
