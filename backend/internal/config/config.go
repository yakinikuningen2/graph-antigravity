package config

import (
	"os"
	"strings"
)

type Config struct {
	Port           string
	DatabaseURL    string
	AllowedOrigins []string
}

func Load() Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/graphtag?sslmode=disable"
	}

	originsEnv := os.Getenv("ALLOWED_ORIGINS")
	var origins []string
	if originsEnv == "" {
		origins = []string{"*"}
	} else {
		for _, o := range strings.Split(originsEnv, ",") {
			trimmed := strings.TrimSpace(o)
			if trimmed != "" {
				origins = append(origins, trimmed)
			}
		}
	}

	return Config{
		Port:           port,
		DatabaseURL:    dbURL,
		AllowedOrigins: origins,
	}
}
