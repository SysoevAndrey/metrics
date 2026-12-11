package main

import (
	"context"
	"log"
	"net/http"

	handlers "github.com/SysoevAndrey/metrics/internal/handler"
	"github.com/SysoevAndrey/metrics/internal/handler/middleware"
	"github.com/SysoevAndrey/metrics/internal/logger"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

func main() {
	if err := parseFlags(); err != nil {
		log.Fatal(err)
	}

	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	if err := logger.Initialize(config.LogLevel); err != nil {
		return err
	}

	ctx := context.Background()

	store, err := newStore()
	if err != nil {
		return err
	}
	if store.closer != nil {
		defer store.closer.Close()
	}

	hook, err := setupBackup(ctx, store.metrics)
	if err != nil {
		return err
	}

	router, err := newRouter(ctx, *store, hook)
	if err != nil {
		return err
	}

	logger.Log.Info("Server started", zap.String("address", config.Host))
	return http.ListenAndServe(config.Host, router)
}

func newRouter(ctx context.Context, store store, hook func(context.Context) error) (http.Handler, error) {
	r := chi.NewRouter()

	valueHandler := handlers.NewValueHandler(store.metrics)
	updateHandler := handlers.NewUpdateHandler(store.metrics)
	indexHandler, err := handlers.NewIndexHandler(store.metrics)
	if err != nil {
		return nil, err
	}
	pingHandler := handlers.NewPingHandler(store.pinger)

	r.Use(middleware.WithLogging)
	r.Use(middleware.WithHashingResponse(config.Key))

	r.Group(func(r chi.Router) {
		r.Use(middleware.WithCompression)

		r.Get("/", indexHandler.GetAll)
		r.Get("/ping", pingHandler.Ping)
		r.Get("/value/{type}/{name}", valueHandler.ByPath)
	})

	r.Group(func(r chi.Router) {
		r.Use(middleware.WithCheckingHash(config.Key))
		r.Use(middleware.WithCompression)

		r.Route("/value", func(r chi.Router) {
			r.Post("/", valueHandler.ByBody)
		})

		r.Route("/update", func(r chi.Router) {
			if hook != nil {
				r.Use(middleware.WithPostHook(hook))
			}

			r.Post("/{type}/{name}/{value}", updateHandler.ByPath)
			r.Post("/", updateHandler.ByBody)
		})

		r.Route("/updates", func(r chi.Router) {
			r.Use(middleware.WithIdempotency(ctx))
			if hook != nil {
				r.Use(middleware.WithPostHook(hook))
			}

			r.Post("/", updateHandler.Batch)
		})
	})

	return r, nil
}
