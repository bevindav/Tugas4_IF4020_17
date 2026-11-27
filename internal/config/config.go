package config

import "os"

type Config struct {
	Address     string
	DatabaseURL string
	Profile     string
}

func Load() Config {
	return Config{
		Address:     value("SERVER_ADDRESS", ":8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Profile:     value("CKKS_PROFILE", "standard"),
	}
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
