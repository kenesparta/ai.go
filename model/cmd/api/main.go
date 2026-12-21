package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"example.com/model/internal/api"
	"example.com/model/internal/api/auth"
	"example.com/model/internal/api/httpapi"
	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/application/fakes"
	"example.com/model/internal/sharedkernel"
)

type denyAllAuth struct{}

func (denyAllAuth) Authenticate(_ context.Context, _ *http.Request) (sharedkernel.Actor, error) {
	return sharedkernel.Actor{}, auth.ErrUnauthenticated
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg, err := api.LoadConfigFromDir("", os.Getenv)
	if err != nil {
		return err
	}
	repo := fakes.NewInMemoryOrderRepository()
	cat := fakes.NewInMemoryCatalog(nil)
	app, err := api.Build(cfg, httpapi.Dependencies{
		Logger:       logger,
		Auth:         denyAllAuth{},
		PlaceOrder:   application.NewPlaceOrder(repo, cat),
		CancelOrder:  application.NewCancelOrder(repo),
		ConfirmOrder: application.NewConfirmOrder(repo),
		OrderQueries: repo,
	})
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		return err
	}
	return api.Run(ctx, ln, app)
}

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", slog.Any("err", err))
		os.Exit(1)
	}
}
