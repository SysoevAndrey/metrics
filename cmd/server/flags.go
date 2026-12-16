package main

import (
	"flag"

	"github.com/caarlos0/env/v6"
)

var config struct {
	Host            string `env:"ADDRESS"`
	LogLevel        string `env:"LOG_LEVEL"`
	StoreInterval   int    `env:"STORE_INTERVAL"`
	FileStoragePath string `env:"FILE_STORAGE_PATH"`
	Restore         bool   `env:"RESTORE"`
	DatabaseDSN     string `env:"DATABASE_DSN"`
	Key             string `env:"KEY"`
}

func parseFlags() error {
	flag.StringVar(&config.Host, "a", "localhost:8080", "host to run server")
	flag.StringVar(&config.LogLevel, "l", "info", "log level")
	flag.IntVar(&config.StoreInterval, "i", 300, "save to store interval")
	flag.StringVar(&config.FileStoragePath, "f", "", "path to metrics storage file")
	flag.BoolVar(&config.Restore, "r", false, "restore data on startup")
	flag.StringVar(&config.DatabaseDSN, "d", "", "database data source name")
	flag.StringVar(&config.Key, "k", "", "secret key")
	flag.Parse()

	err := env.Parse(&config)
	if err != nil {
		return err
	}

	return nil
}
