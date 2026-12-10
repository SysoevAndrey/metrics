package main

import (
	"flag"

	"github.com/caarlos0/env/v6"
)

var config struct {
	Host           string `env:"ADDRESS"`
	PollInterval   int    `env:"POLL_INTERVAL"`
	ReportInterval int    `env:"REPORT_INTERVAL"`
	Key            string `env:"KEY"`
	RateLimit      int    `env:"RATE_LIMIT"`
}

func parseFlags() error {
	flag.StringVar(&config.Host, "a", "localhost:8080", "target server host")
	flag.IntVar(&config.PollInterval, "p", 2, "poll interval in seconds")
	flag.IntVar(&config.ReportInterval, "r", 10, "report interval in seconds")
	flag.StringVar(&config.Key, "k", "", "secret key")
	flag.IntVar(&config.RateLimit, "l", 5, "simultaneous requests rate limit")
	flag.Parse()

	err := env.Parse(&config)
	if err != nil {
		return err
	}

	return nil
}
