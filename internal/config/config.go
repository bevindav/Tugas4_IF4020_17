package config

import "os"

import (
	"bufio"
	"strings"
)

type Config struct {
	Address     string
	DatabaseURL string
	Profile     string
}

func Load() Config {
	file := readEnvFile(".env")
	return Config{
		Address:     value(file, "SERVER_ADDRESS", ":8080"),
		DatabaseURL: value(file, "DATABASE_URL", ""),
		Profile:     value(file, "CKKS_PROFILE", "standard"),
	}
}

func value(file map[string]string, key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	if v := file[key]; v != "" {
		return v
	}
	return fallback
}

func readEnvFile(path string) map[string]string {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), "=")
		if ok {
			values[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return values
}
