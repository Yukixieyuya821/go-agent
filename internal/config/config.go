package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr             string
	GinMode              string
	DefaultMaxIterations int
	DefaultMaxDuration   time.Duration
	DefaultMaxToolCalls  int
	MaxInputTokens       int
	CompressionEnabled   bool
	CompressionThreshold float64
	ProtectRecentTokens  int
	ModelBaseURL         string
	ModelAPIKey          string
	ModelName            string
	ModelRequestTimeout  time.Duration
}

// LoadDotEnv loads the local environment file without overriding variables
// already supplied by the process environment. A missing file is ignored.
// ENV_FILE can be used to point at an alternative dotenv file.
func LoadDotEnv() error {
	filename := strings.TrimSpace(os.Getenv("ENV_FILE"))
	if filename == "" {
		filename = ".env"
	}
	if err := godotenv.Load(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func Load() Config {
	// Configuration is intentionally self-contained so every binary that uses
	// config.Load() gets the same dotenv behavior. Existing process variables
	// retain precedence because godotenv.Load never overwrites them.
	_ = LoadDotEnv()
	return Config{
		HTTPAddr:             env("HTTP_ADDR", ":8080"),
		GinMode:              NormalizeGinMode(env("GIN_MODE", gin.ReleaseMode)),
		DefaultMaxIterations: envInt("DEFAULT_MAX_ITERATIONS", 20),
		DefaultMaxDuration:   time.Duration(envInt("DEFAULT_MAX_DURATION_SECONDS", 180)) * time.Second,
		DefaultMaxToolCalls:  envInt("DEFAULT_MAX_TOOL_CALLS", 30),
		MaxInputTokens:       envInt("MAX_INPUT_TOKENS", 12000),
		CompressionEnabled:   envBool("COMPRESSION_ENABLED", true),
		CompressionThreshold: envFloat("COMPRESSION_THRESHOLD", 0.70),
		ProtectRecentTokens:  envInt("PROTECT_RECENT_TOKENS", 12000),
		ModelBaseURL:         env("MODEL_BASE_URL", ""),
		ModelAPIKey:          os.Getenv("MODEL_API_KEY"),
		ModelName:            env("MODEL_NAME", "mock-model"),
		ModelRequestTimeout:  time.Duration(envInt("MODEL_TIMEOUT_SECONDS", 60)) * time.Second,
	}
}

func NormalizeGinMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case gin.DebugMode, gin.TestMode:
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return gin.ReleaseMode
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func envInt(k string, d int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil && v > 0 {
		return v
	}
	return d
}
func envBool(k string, d bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(k)); err == nil {
		return v
	}
	return d
}
func envFloat(k string, d float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(k), 64); err == nil {
		return v
	}
	return d
}
