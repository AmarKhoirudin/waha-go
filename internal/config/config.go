package config

import (
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
)

const (
	Version    = "2026.12.1"
	EngineName = "GOWS"
	TierName   = "PLUS"
)

type Config struct {
	Host string
	Port string

	// API authentication (plain string or "sha512:<hex>")
	APIKey          string
	APIKeyPlainText string

	// Dashboard settings
	DashboardEnabled  bool
	DashboardUsername string
	DashboardPassword string

	// Swagger settings
	SwaggerEnabled  bool
	SwaggerUsername string
	SwaggerPassword string

	// Storage & Media
	DataDir          string
	MediaDir         string
	BaseURL          string
	DownloadMedia    bool
	MaxMediaSizeMB   int64
	PrintQR          bool
	RestartAllOnBoot bool

	// Auto-start sessions (comma-separated, e.g. "default" or "default,sales")
	StartSessions []string

	// Default global webhook (applied to sessions if configured via env)
	HookURL          string
	HookEvents       []string
	HookHMACKey      string
	HookRetries      int
	HookRetryDelay   int
	HookRetryPolicy  string
	HookCustomHeader map[string]string

	// Logging
	LogLevel string
}

func Load() *Config {
	port := getEnv("WHATSAPP_API_PORT", getEnv("PORT", "3000"))
	host := getEnv("WHATSAPP_API_HOSTNAME", "0.0.0.0")

	baseURL := strings.TrimRight(getEnv("WAHA_BASE_URL", ""), "/")
	if baseURL == "" {
		schema := getEnv("WHATSAPP_API_SCHEMA", "http")
		pubHost := getEnv("WHATSAPP_API_PUBLIC_HOST", "localhost")
		baseURL = schema + "://" + pubHost + ":" + port
	}

	dataDir := getEnv("WAHA_DATA_DIR", "./.sessions")
	mediaDir := getEnv("WAHA_MEDIA_DIR", dataDir+"/media")

	var startSessions []string
	if raw := strings.TrimSpace(os.Getenv("WHATSAPP_START_SESSION")); raw != "" {
		for _, s := range strings.Split(raw, ",") {
			if name := strings.TrimSpace(s); name != "" {
				startSessions = append(startSessions, name)
			}
		}
	}

	var hookEvents []string
	if raw := strings.TrimSpace(os.Getenv("WHATSAPP_HOOK_EVENTS")); raw != "" {
		for _, e := range strings.Split(raw, ",") {
			if ev := strings.TrimSpace(e); ev != "" {
				hookEvents = append(hookEvents, ev)
			}
		}
	} else {
		hookEvents = []string{"message", "session.status"}
	}

	apiKey := strings.TrimSpace(os.Getenv("WHATSAPP_API_KEY"))
	apiKeyPlain := strings.TrimSpace(os.Getenv("WHATSAPP_API_KEY_PLAIN"))
	if apiKeyPlain == "" && !strings.HasPrefix(apiKey, "sha512:") {
		apiKeyPlain = apiKey
	}

	return &Config{
		Host: host,
		Port: port,

		APIKey:          apiKey,
		APIKeyPlainText: apiKeyPlain,

		DashboardEnabled:  getEnvBool("WAHA_DASHBOARD_ENABLED", true),
		DashboardUsername: getEnv("WAHA_DASHBOARD_USERNAME", "waha"),
		DashboardPassword: getEnv("WAHA_DASHBOARD_PASSWORD", "waha"),

		SwaggerEnabled:  getEnvBool("WHATSAPP_SWAGGER_ENABLED", true),
		SwaggerUsername: getEnv("WHATSAPP_SWAGGER_USERNAME", ""),
		SwaggerPassword: getEnv("WHATSAPP_SWAGGER_PASSWORD", ""),

		DataDir:          dataDir,
		MediaDir:         mediaDir,
		BaseURL:          baseURL,
		DownloadMedia:    getEnvBool("WHATSAPP_DOWNLOAD_MEDIA", true),
		MaxMediaSizeMB:   int64(getEnvInt("WAHA_MAX_MEDIA_SIZE_MB", 50)),
		PrintQR:          getEnvBool("WAHA_PRINT_QR", true),
		RestartAllOnBoot: getEnvBool("WHATSAPP_RESTART_ALL_SESSIONS", true),

		StartSessions: startSessions,

		HookURL:         strings.TrimSpace(os.Getenv("WHATSAPP_HOOK_URL")),
		HookEvents:      hookEvents,
		HookHMACKey:     strings.TrimSpace(os.Getenv("WHATSAPP_HOOK_HMAC_KEY")),
		HookRetries:     getEnvInt("WHATSAPP_HOOK_RETRIES_ATTEMPTS", 3),
		HookRetryDelay:  getEnvInt("WHATSAPP_HOOK_RETRIES_DELAY_SECONDS", 2),
		HookRetryPolicy: getEnv("WHATSAPP_HOOK_RETRIES_POLICY", "exponential"),

		LogLevel: strings.ToLower(getEnv("WAHA_LOG_LEVEL", "info")),
	}
}

// VerifyAPIKey validates an incoming API key against plain or sha512:<hex> configuration.
func (c *Config) VerifyAPIKey(candidate string) bool {
	if c.APIKey == "" {
		return true
	}
	if strings.HasPrefix(c.APIKey, "sha512:") {
		expectedHex := strings.TrimPrefix(c.APIKey, "sha512:")
		sum := sha512.Sum512([]byte(candidate))
		gotHex := hex.EncodeToString(sum[:])
		return subtle.ConstantTimeCompare([]byte(strings.ToLower(expectedHex)), []byte(gotHex)) == 1
	}
	return subtle.ConstantTimeCompare([]byte(c.APIKey), []byte(candidate)) == 1
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func getEnvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
