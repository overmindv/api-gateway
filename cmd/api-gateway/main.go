package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	contentclient "github.com/overmindv/api-gateway/internal/client/content"
	"github.com/overmindv/api-gateway/internal/client/entities"
	"github.com/overmindv/api-gateway/internal/client/feed"
	"github.com/overmindv/api-gateway/internal/client/media"
	"github.com/overmindv/api-gateway/internal/client/rating"
	"github.com/overmindv/api-gateway/internal/client/recommendations"
	"github.com/overmindv/api-gateway/internal/client/taskhunter"
	"github.com/overmindv/api-gateway/internal/client/tasks"
	"github.com/overmindv/api-gateway/internal/client/users"
	"github.com/overmindv/api-gateway/internal/config"
	graphqldelivery "github.com/overmindv/api-gateway/internal/graphql"
	"github.com/overmindv/api-gateway/internal/middleware"
	"github.com/overmindv/api-gateway/internal/server"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		log.Error("load configuration", "error", err)
		os.Exit(1)
	}

	requestLog, closeRequestLog, err := requestLogger(cfg.HTTP.RequestLogPath, log)
	if err != nil {
		log.Error("initialize request logger", "error", err)
		os.Exit(1)
	}
	defer closeRequestLog()

	stopTracing, err := startTracing(context.Background())
	if err != nil {
		log.Warn("trace exporter unavailable", "error", err)
	} else {
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := stopTracing(ctx); err != nil {
				log.Warn("flush traces", "error", err)
			}
		}()
	}

	usersService := users.New(cfg.Users, requestLog)
	entitiesService := entities.NewWithGatewayToken(cfg.Entities.URL, cfg.Entities.GatewayToken, cfg.Entities.Timeout, requestLog)
	tasksService := tasks.New(cfg.Tasks.URL, cfg.Tasks.Timeout, requestLog)
	taskHunterService := taskhunter.New(cfg.TaskHunter.URL, cfg.TaskHunter.Token, cfg.TaskHunter.Timeout, requestLog)
	mediaService := media.New(cfg.Media.URL, cfg.Media.Token, cfg.Media.Timeout, requestLog)
	feedService := feed.New(cfg.Feed.URL, cfg.Feed.Token, cfg.Feed.Timeout, requestLog)
	var recommendationsService recommendations.Service
	if cfg.Recommendations.URL != "" {
		recommendationsService = recommendations.New(cfg.Recommendations.URL, cfg.Recommendations.Token, cfg.Recommendations.Timeout, requestLog)
	}
	var ratingService rating.Service
	if cfg.Rating.URL != "" {
		ratingService = rating.New(cfg.Rating.URL, cfg.Rating.Token, cfg.Rating.Timeout, requestLog)
	}
	var contentService contentclient.Service
	if cfg.Content.Address != "" {
		client, err := contentclient.New(cfg.Content)
		if err != nil {
			log.Error("initialize content client", "error", err)
			os.Exit(1)
		}
		defer func() { _ = client.Close() }()
		contentService = client
	}
	authenticator := middleware.NewJWTAuthenticator(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AdminUserIDs)
	if cfg.JWT.JWKSURL != "" {
		asymmetric, signingErr := middleware.NewJWKSAuthenticator(cfg.JWT.JWKSURL, cfg.JWT.Issuer, cfg.JWT.Audience, cfg.JWT.Secret, cfg.JWT.LegacyUntil)
		if signingErr != nil {
			log.Error("initialize JWT verifier", "error", signingErr)
			os.Exit(1)
		}
		authenticator = asymmetric
	}
	authenticator.SetSessionVerifier(usersService)
	httpServer := server.NewWithServices(cfg.HTTP, usersService, entitiesService, tasksService, taskHunterService, mediaService, feedService, recommendationsService, usersService, authenticator, cfg.Session.Secure, log, requestLog, graphqldelivery.HandlerOptions{
		Content: contentService,
		Rating:  ratingService,
	})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := httpServer.Run(ctx); err != nil {
		log.Error("run api-gateway", "error", err)
		os.Exit(1)
	}
}

// requestLogger создаёт отдельный JSON-логгер для пользовательских HTTP-запросов
// и upstream-вызовов. Если путь не задан, используется основной stdout logger.
func requestLogger(path string, fallback *slog.Logger) (*slog.Logger, func(), error) {
	if path == "" {
		return fallback, func() {}, nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, nil, fmt.Errorf("create request log directory: %w", err)
	}

	// Путь задаётся доверенной конфигурацией оператора, а не данными запроса.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec
	if err != nil {
		return nil, nil, fmt.Errorf("open request log file: %w", err)
	}

	return slog.New(slog.NewJSONHandler(file, nil)), func() { _ = file.Close() }, nil
}
