package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
)

const maxAccrualConcurrency = 100

var ErrAppConfig = errors.New("app config error")

type AppConfig struct {
	Address            string
	DatabaseURI        string
	AccrualAddress     string
	Secret             string
	AccrualConcurrency int
}

func NewAppConfig() (AppConfig, error) {
	var cfg AppConfig
	flag.StringVar(&cfg.Address, "a", "localhost:8080", "The address to listen on")
	flag.StringVar(&cfg.DatabaseURI, "d", "", "The database url")
	flag.StringVar(&cfg.AccrualAddress, "r", "", "The accrual address")
	flag.StringVar(&cfg.Secret, "s", "", "The secret")
	flag.IntVar(&cfg.AccrualConcurrency, "c", 10, "The number of concurrent requests")
	flag.Parse()

	if v := os.Getenv("RUN_ADDRESS"); v != "" {
		cfg.Address = v
	}

	if v := os.Getenv("DATABASE_URI"); v != "" {
		cfg.DatabaseURI = v
	}

	if v := os.Getenv("ACCRUAL_SYSTEM_ADDRESS"); v != "" {
		cfg.AccrualAddress = v
	}

	if v := os.Getenv("SECRET"); v != "" {
		cfg.Secret = v
	}
	if cfg.Secret == "" {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		cfg.Secret = hex.EncodeToString(b)
	}

	if v := os.Getenv("ACCRUAL_CONCURRENCY"); v != "" {
		value, err := strconv.Atoi(v)
		if err != nil {
			return cfg, fmt.Errorf("%w: ACCRUAL_CONCURRENCY must be a number: %w", ErrAppConfig, err)
		}
		cfg.AccrualConcurrency = value
	}
	if cfg.AccrualConcurrency < 1 {
		return cfg, fmt.Errorf("%w: accrual concurrency (-c, ACCRUAL_CONCURRENCY) must be at least 1, got %d", ErrAppConfig, cfg.AccrualConcurrency)
	}
	if cfg.AccrualConcurrency > maxAccrualConcurrency {
		cfg.AccrualConcurrency = maxAccrualConcurrency
	}

	return cfg, nil
}
