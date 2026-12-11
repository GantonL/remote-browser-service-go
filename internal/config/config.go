package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port               string
	BrowserIdleTimeout time.Duration
	MaxPages           int
	ChromePath         string
	WebhookOrigin      string
	JobTimeout         time.Duration
	WebhookTimeout     time.Duration
	WebhookRetries     int
}

func Load() Config {
	port := env("PORT", "3000")
	origin := os.Getenv("WEBHOOK_ORIGIN")
	if d := os.Getenv("RAILWAY_PRIVATE_DOMAIN"); origin == "" && d != "" {
		origin = "http://" + d + ":" + port
	}
	return Config{
		Port:               port,
		WebhookOrigin:      origin,
		BrowserIdleTimeout: time.Duration(envInt("BROWSER_IDLE_DEBOUNCE_TIME", 60000)) * time.Millisecond,
		MaxPages:           envInt("MAX_PAGES", 10),
		ChromePath:         firstNonEmpty(os.Getenv("CHROME_PATH"), os.Getenv("PUPPETEER_EXECUTABLE_PATH")),
		JobTimeout:         time.Duration(envInt("PDF_JOB_TIMEOUT", 120000)) * time.Millisecond,
		WebhookTimeout:     time.Duration(envInt("WEBHOOK_TIMEOUT", 30000)) * time.Millisecond,
		WebhookRetries:     envInt("WEBHOOK_RETRIES", 3),
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return n
	}
	return def
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
