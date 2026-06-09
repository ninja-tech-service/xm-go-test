package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/ninja-tech-service/xm-go-test/internal/auth"
	"github.com/ninja-tech-service/xm-go-test/internal/config"
	"github.com/ninja-tech-service/xm-go-test/internal/event"
	"github.com/ninja-tech-service/xm-go-test/internal/logger"
	"github.com/ninja-tech-service/xm-go-test/internal/repository/postgres"
	"github.com/ninja-tech-service/xm-go-test/internal/service"
	httptransport "github.com/ninja-tech-service/xm-go-test/internal/transport/http"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.Getenv("CONFIG_PATH"))
	if err != nil {
		return err
	}

	log := logger.New(cfg.Log)
	log.Info("starting xm-go-test", "version", version)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.Postgres)
	if err != nil {
		return err
	}
	defer pool.Close()
	log.Info("connected to postgres")

	repo := postgres.NewRepository(pool)
	svc := service.NewService(repo)

	tokens := auth.NewTokenManager(cfg.Auth.JWTSecret, cfg.Auth.TokenTTL, cfg.Auth.Issuer)
	authn := auth.NewAuthenticator(cfg.Auth.Username, cfg.Auth.Password)

	var wg sync.WaitGroup
	if cfg.Kafka.Enabled {
		publisher := event.NewPublisher(cfg.Kafka.Brokers, cfg.Kafka.Topic)
		defer func() { _ = publisher.Close() }()

		relay := event.NewRelay(repo, publisher, cfg.Kafka.PollInterval, cfg.Kafka.BatchSize, log)
		wg.Add(1)
		go func() {
			defer wg.Done()
			relay.Run(ctx)
		}()
	} else {
		log.Warn("kafka disabled: outbox events will not be published")
	}

	router := httptransport.NewRouter(httptransport.Deps{
		Logger:    log,
		Ready:     repo.Ping,
		Companies: svc,
		Tokens:    tokens,
		Authn:     authn,
	})
	server := httptransport.NewServer(cfg.Server, router, log)

	err = server.Run(ctx)
	wg.Wait()
	return err
}
