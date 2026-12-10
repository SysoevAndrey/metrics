package main

import (
	"log"
	"time"

	"github.com/SysoevAndrey/metrics/internal/agent"
)

func main() {
	if err := parseFlags(); err != nil {
		log.Fatal(err)
	}

	a := agent.NewAgent(
		time.Duration(config.PollInterval)*time.Second,
		time.Duration(config.ReportInterval)*time.Second,
		config.Key,
		config.Host,
		config.RateLimit,
	)

	err := a.Run()
	if err != nil {
		panic(err)
	}
}
