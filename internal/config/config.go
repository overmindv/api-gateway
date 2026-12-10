package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTP            HTTP
	Users           Users
	Entities        Entities
	Tasks           Tasks
	TaskHunter      TaskHunter
	Media           Media
	Feed            Feed
	Recommendations Recommendations
	Rating          Rating
	Content         Content
	JWT             JWT
	Session         Session
}

type HTTP struct {
	Production      bool
	TrustedProxies  []netip.Prefix
	Address         string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	CORSOrigins     []string
	RequestLogPath  string
}

type Users struct {
	LoginContextSecret string
	GraphQLURL         string
	HealthURL          string
	Timeout            time.Duration
}
type Entities struct {
	URL          string
	Timeout      time.Duration
	GatewayToken string
}

type Tasks struct {
	URL     string
	Timeout time.Duration
}

type TaskHunter struct {
	URL     string
	Token   string
	Timeout time.Duration
}

type Media struct {
	URL     string
	Token   string
	Timeout time.Duration
}

type Feed struct {
	URL     string
	Token   string
	Timeout time.Duration
}

type Recommendations struct {
	URL     string
	Token   string
	Timeout time.Duration
}

type Rating struct {
	URL     string
	Token   string
	Timeout time.Duration
}

type Content struct {
	Address         string
	ServiceToken    string
	ModerationToken string
	CAFile          string
	Timeout         time.Duration
	Insecure        bool
}

type JWT struct {
	Secret       string
	Issuer       string
	AdminUserIDs []string
	JWKSURL      string
	Audience     string
	LegacyUntil  time.Time
}

// Session описывает атрибуты httpOnly session cookie.
type Session struct {
	Secure bool
}

// Load читает конфигурацию api-gateway из environment.
// На вход не получает параметров, на выход возвращает нормализованный Config или ошибку валидации.
func Load() (Config, error) {
	port := strings.TrimPrefix(env("PORT", "8081"), ":")
	graphqlURL := env("USERS_GRAPHQL_URL", "http://localhost:8080/query")

	cfg := Config{
		HTTP: HTTP{
			Address:         ":" + port,
			ReadTimeout:     envDuration("HTTP_READ_TIMEOUT", 5*time.Second),
			WriteTimeout:    envDuration("HTTP_WRITE_TIMEOUT", 45*time.Second),
			IdleTimeout:     envDuration("HTTP_IDLE_TIMEOUT", 60*time.Second),
			ShutdownTimeout: envDuration("SHUTDOWN_TIMEOUT", 10*time.Second),
			CORSOrigins:     envCSV("CORS_ORIGINS", []string{"http://localhost:5173"}),
			RequestLogPath:  env("REQUEST_LOG_PATH", ""),
		},
		Users: Users{
			GraphQLURL: graphqlURL,
			HealthURL:  env("USERS_HEALTH_URL", deriveHealthURL(graphqlURL)),
			Timeout:    envDuration("USERS_TIMEOUT", 5*time.Second),
		},
		Entities: Entities{
			URL:          env("ENTITIES_URL", "http://localhost:8082"),
			Timeout:      envDuration("ENTITIES_TIMEOUT", 5*time.Second),
			GatewayToken: os.Getenv("ENTITIES_GATEWAY_TOKEN"),
		},
		Tasks: Tasks{
			URL:     env("TASKS_URL", "http://localhost:8083"),
			Timeout: envDuration("TASKS_TIMEOUT", 5*time.Second),
		},
		TaskHunter: TaskHunter{
			URL:     env("TASK_HUNTER_URL", "http://localhost:8084"),
			Token:   strings.TrimSpace(os.Getenv("TASK_HUNTER_TOKEN")),
			Timeout: envDuration("TASK_HUNTER_TIMEOUT", 10*time.Second),
		},
		Media: Media{
			URL:     env("MEDIA_URL", "http://localhost:8085"),
			Token:   strings.TrimSpace(os.Getenv("MEDIA_TOKEN")),
			Timeout: envDuration("MEDIA_TIMEOUT", 10*time.Second),
		},
		Feed: Feed{
			URL:     env("FEED_URL", "http://localhost:8087"),
			Token:   strings.TrimSpace(os.Getenv("FEED_TOKEN")),
			Timeout: envDuration("FEED_TIMEOUT", 10*time.Second),
		},
		Recommendations: Recommendations{
			URL:     strings.TrimSpace(os.Getenv("RECOMMENDATIONS_URL")),
			Token:   strings.TrimSpace(os.Getenv("RECOMMENDATIONS_SERVICE_TOKEN")),
			Timeout: envDuration("RECOMMENDATIONS_TIMEOUT", 30*time.Second),
		},
		Rating: Rating{
			URL:     strings.TrimSpace(os.Getenv("RATING_URL")),
			Token:   strings.TrimSpace(os.Getenv("RATING_HTTP_TOKEN")),
			Timeout: envDuration("RATING_TIMEOUT", 6*time.Second),
		},
		JWT: JWT{
			Secret:       env("JWT_SECRET", "local-development-secret-change-me"),
			Issuer:       env("JWT_ISSUER", "users"),
			AdminUserIDs: envCSV("ADMIN_USER_IDS", nil),
		},
		Session: Session{
			// По умолчанию cookie помечается Secure; для локальной разработки over http выставляют SESSION_COOKIE_SECURE=false.
			Secure: envBool("SESSION_COOKIE_SECURE", true),
		},
	}

	if err := configureBrowserSecurity(&cfg); err != nil {
		return Config{}, err
	}
	contentConfig, contentErr := loadContent(cfg.HTTP.Production)
	if contentErr != nil {
		return Config{}, contentErr
	}
	cfg.Content = contentConfig
	if token := cfg.Content.ServiceToken; token != "" && (token == cfg.JWT.Secret || token == cfg.Media.Token ||
		token == cfg.Feed.Token || token == cfg.TaskHunter.Token || token == cfg.Recommendations.Token) {
		return Config{}, fmt.Errorf("CONTENT_GRPC_SERVICE_TOKEN must be distinct from other credentials")
	}
	if token := cfg.Content.ModerationToken; token != "" && (token == cfg.JWT.Secret || token == cfg.Media.Token ||
		token == cfg.Feed.Token || token == cfg.TaskHunter.Token || token == cfg.Recommendations.Token || token == cfg.Entities.GatewayToken) {
		return Config{}, fmt.Errorf("CONTENT_GRPC_MODERATION_TOKEN must be distinct from other credentials")
	}
	if err := configureJWKS(&cfg); err != nil {
		return Config{}, err
	}

	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return Config{}, fmt.Errorf("PORT must be a valid TCP port: %w", err)
	}

	parsedGraphQLURL, err := url.Parse(cfg.Users.GraphQLURL)
	if err != nil {
		return Config{}, fmt.Errorf("USERS_GRAPHQL_URL: %w", err)
	}

	if parsedGraphQLURL.Host == "" || (parsedGraphQLURL.Scheme != httpScheme && parsedGraphQLURL.Scheme != httpsScheme) {
		return Config{}, fmt.Errorf("USERS_GRAPHQL_URL must be an absolute HTTP(S) URL")
	}

	if cfg.Users.Timeout <= 0 {
		return Config{}, fmt.Errorf("USERS_TIMEOUT must be positive")
	}
	parsedEntitiesURL, err := url.Parse(cfg.Entities.URL)
	if err != nil || parsedEntitiesURL.Host == "" || (parsedEntitiesURL.Scheme != httpScheme && parsedEntitiesURL.Scheme != httpsScheme) {
		return Config{}, fmt.Errorf("ENTITIES_URL must be an absolute HTTP(S) URL")
	}
	if cfg.Entities.Timeout <= 0 {
		return Config{}, fmt.Errorf("ENTITIES_TIMEOUT must be positive")
	}
	if token := cfg.Entities.GatewayToken; token != "" && (len(token) < 32 || len(token) > 512 ||
		strings.ContainsFunc(token, func(r rune) bool { return r < 0x21 || r > 0x7e })) {
		return Config{}, fmt.Errorf("ENTITIES_GATEWAY_TOKEN must contain 32-512 printable ASCII characters without spaces")
	}
	parsedTasksURL, err := url.Parse(cfg.Tasks.URL)
	if err != nil || parsedTasksURL.Host == "" || (parsedTasksURL.Scheme != httpScheme && parsedTasksURL.Scheme != httpsScheme) {
		return Config{}, fmt.Errorf("TASKS_URL must be an absolute HTTP(S) URL")
	}
	if cfg.Tasks.Timeout <= 0 {
		return Config{}, fmt.Errorf("TASKS_TIMEOUT must be positive")
	}
	parsedTaskHunterURL, err := url.Parse(cfg.TaskHunter.URL)
	if err != nil || parsedTaskHunterURL.Host == "" || (parsedTaskHunterURL.Scheme != httpScheme && parsedTaskHunterURL.Scheme != httpsScheme) {
		return Config{}, fmt.Errorf("TASK_HUNTER_URL must be an absolute HTTP(S) URL")
	}
	if cfg.TaskHunter.Token == "" {
		return Config{}, fmt.Errorf("TASK_HUNTER_TOKEN must not be empty")
	}
	if cfg.TaskHunter.Timeout <= 0 {
		return Config{}, fmt.Errorf("TASK_HUNTER_TIMEOUT must be positive")
	}
	parsedMediaURL, err := url.Parse(cfg.Media.URL)
	if err != nil || parsedMediaURL.Host == "" || (parsedMediaURL.Scheme != httpScheme && parsedMediaURL.Scheme != httpsScheme) {
		return Config{}, fmt.Errorf("MEDIA_URL must be an absolute HTTP(S) URL")
	}
	if cfg.Media.Token == "" {
		return Config{}, fmt.Errorf("MEDIA_TOKEN must not be empty")
	}
	if cfg.Media.Timeout <= 0 {
		return Config{}, fmt.Errorf("MEDIA_TIMEOUT must be positive")
	}
	parsedFeedURL, err := url.Parse(cfg.Feed.URL)
	if err != nil || parsedFeedURL.Host == "" || (parsedFeedURL.Scheme != httpScheme && parsedFeedURL.Scheme != httpsScheme) {
		return Config{}, fmt.Errorf("FEED_URL must be an absolute HTTP(S) URL")
	}
	if cfg.Feed.Token == "" {
		return Config{}, fmt.Errorf("FEED_TOKEN must not be empty")
	}
	if cfg.Feed.Timeout <= 0 {
		return Config{}, fmt.Errorf("FEED_TIMEOUT must be positive")
	}

	if cfg.Recommendations.URL != "" {
		parsed, err := url.Parse(cfg.Recommendations.URL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != httpScheme && parsed.Scheme != httpsScheme) || parsed.User != nil {
			return Config{}, fmt.Errorf("RECOMMENDATIONS_URL must be an absolute HTTP(S) URL without credentials")
		}
		if cfg.Recommendations.Token == "" {
			return Config{}, fmt.Errorf("RECOMMENDATIONS_SERVICE_TOKEN must not be empty when enabled")
		}
		if cfg.Recommendations.Timeout <= 0 {
			return Config{}, fmt.Errorf("RECOMMENDATIONS_TIMEOUT must be positive")
		}
	}

	if cfg.Rating.URL != "" {
		parsed, err := url.Parse(cfg.Rating.URL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != httpScheme && parsed.Scheme != httpsScheme) ||
			parsed.User != nil || parsed.ForceQuery || parsed.RawQuery != "" || strings.Contains(cfg.Rating.URL, "#") {
			return Config{}, fmt.Errorf("RATING_URL must be an absolute HTTP(S) URL without credentials")
		}
		if cfg.Rating.Token == "" || cfg.Rating.Timeout <= 0 {
			return Config{}, fmt.Errorf("RATING_HTTP_TOKEN and positive RATING_TIMEOUT are required")
		}
	}

	if cfg.JWT.Secret == "" && cfg.JWT.JWKSURL == "" {
		return Config{}, fmt.Errorf("JWT_SECRET must not be empty")
	}

	return cfg, nil
}

// deriveHealthURL строит health endpoint из GraphQL URL Users.
// На вход получает GraphQL URL, на выход возвращает URL healthcheck endpoint.
func deriveHealthURL(graphqlURL string) string {
	parsed, err := url.Parse(graphqlURL)
	if err != nil {
		return "http://localhost:8080/health"
	}

	parsed.Path = "/health"
	parsed.RawQuery = ""

	return parsed.String()
}

// env возвращает значение environment variable или fallback.
// На вход получает имя переменной и fallback, на выход возвращает непустое значение.
func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}

// envDuration читает duration из environment variable.
// На вход получает имя переменной и fallback, на выход возвращает parsed duration или fallback при ошибке.
func envDuration(key string, fallback time.Duration) time.Duration {
	value, err := time.ParseDuration(env(key, fallback.String()))
	if err != nil {
		return fallback
	}

	return value
}

// envBool читает boolean из environment variable и возвращает fallback при ошибке формата.
// На вход получает имя переменной и fallback, на выход возвращает parsed boolean или fallback.
func envBool(key string, fallback bool) bool {
	value, err := strconv.ParseBool(env(key, ""))
	if err != nil {
		return fallback
	}

	return value
}

// envCSV читает CSV-список из environment variable.
// На вход получает имя переменной и fallback, на выход возвращает очищенный список или fallback.
func envCSV(key string, fallback []string) []string {
	result := make([]string, 0)
	for _, item := range strings.Split(env(key, strings.Join(fallback, ",")), ",") {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}

	if len(result) == 0 {
		return fallback
	}

	return result
}
