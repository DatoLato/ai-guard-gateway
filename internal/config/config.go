package config

import (
	"os"
	"strconv"
	"strings"
)

// providerDefaults — известные пресеты базовых URL. Все они OpenAI-совместимые,
// поэтому работают через единый клиент.
var providerDefaults = map[string]string{
	"openai":   "https://api.openai.com",
	"kimi":     "https://api.moonshot.cn/v1",
	"moonshot": "https://api.moonshot.cn/v1",
}

// Режимы guardrails.
const (
	GuardrailsModeLog   = "log"
	GuardrailsModeBlock = "block"
)

type Config struct {
	ListenAddr             string
	ProviderName           string // "mock" | "openai" | "kimi"
	UpstreamBaseURL        string
	UpstreamAPIKey         string
	DatabaseURL            string
	AuthMode               string // "static" | "db"
	StaticKeys             []string
	RateLimitRPS           float64
	RateLimitBurst         int
	GuardrailsMode         string // "log" | "block"
	InjectionThreshold     float64
	InjectionClassifierURL string  // URL ML-сайдкара, пусто — без ML
	InjectionMLBlock       float64 // порог самостоятельной блокировки ML
	InjectionMLTimeoutMs   int     // таймаут вызова сайдкара
}

func Load() Config {
	c := Config{
		ListenAddr:             getenv("LISTEN_ADDR", ":8080"),
		ProviderName:           strings.ToLower(getenv("PROVIDER", "")),
		UpstreamBaseURL:        os.Getenv("UPSTREAM_BASE_URL"),
		UpstreamAPIKey:         os.Getenv("UPSTREAM_API_KEY"),
		DatabaseURL:            os.Getenv("DATABASE_URL"),
		AuthMode:               getenv("AUTH_MODE", "static"),
		RateLimitRPS:           getFloat("RATE_LIMIT_RPS", 5),
		RateLimitBurst:         getInt("RATE_LIMIT_BURST", 20),
		GuardrailsMode:         strings.ToLower(getenv("GUARDRAILS_MODE", GuardrailsModeLog)),
		InjectionThreshold:     getFloat("GUARDRAILS_INJECTION_THRESHOLD", 2.0),
		InjectionClassifierURL: os.Getenv("INJECTION_CLASSIFIER_URL"),
		InjectionMLBlock:       getFloat("GUARDRAILS_INJECTION_ML_BLOCK", 0.9),
		InjectionMLTimeoutMs:   getInt("INJECTION_CLASSIFIER_TIMEOUT_MS", 2000),
	}

	if c.GuardrailsMode != GuardrailsModeBlock {
		c.GuardrailsMode = GuardrailsModeLog
	}

	// Выбор провайдера: без ключа — mock; с ключом без явного PROVIDER — openai.
	if c.UpstreamAPIKey == "" {
		c.ProviderName = "mock"
	} else if c.ProviderName == "" {
		c.ProviderName = "openai"
	}

	// База провайдера: явный UPSTREAM_BASE_URL побеждает, иначе пресет.
	if c.UpstreamBaseURL == "" {
		if base, ok := providerDefaults[c.ProviderName]; ok {
			c.UpstreamBaseURL = base
		} else {
			c.UpstreamBaseURL = providerDefaults["openai"]
		}
	}

	// Без БД статические ключи — единственный рабочий режим.
	if c.DatabaseURL == "" {
		c.AuthMode = "static"
	}
	for _, k := range strings.Split(os.Getenv("API_KEYS"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			c.StaticKeys = append(c.StaticKeys, k)
		}
	}
	return c
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getFloat(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}
