package util

import "os"

type Config struct {
    DatabaseURL string
    HTTPAddr    string
}

func LoadConfig() *Config {
    dbURL := os.Getenv("DATABASE_URL")
    if dbURL == "" {
        dbURL = "postgres://postgres:postgres@db:5432/cardgame?sslmode=disable"
    }
    httpAddr := os.Getenv("HTTP_ADDR")
    if httpAddr == "" {
        httpAddr = "0.0.0.0:8080"
    }
    return &Config{DatabaseURL: dbURL, HTTPAddr: httpAddr}
}
