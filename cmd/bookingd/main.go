// Command bookingd runs the booking gRPC service. It defaults to an in-memory
// backend so it starts with no dependencies; set BOOKING_BACKEND=postgres with a
// DSN to use PostgreSQL.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	bookingv1 "github.com/MrRICBJ/booking-service/gen/booking/v1"
	"github.com/MrRICBJ/booking-service/internal/adapter/grpcsrv"
	"github.com/MrRICBJ/booking-service/internal/adapter/memory"
	"github.com/MrRICBJ/booking-service/internal/adapter/postgres"
	"github.com/MrRICBJ/booking-service/internal/platform/config"
	"github.com/MrRICBJ/booking-service/internal/platform/observability"
	"github.com/MrRICBJ/booking-service/internal/platform/sys"
	"github.com/MrRICBJ/booking-service/internal/usecase"
)

func main() {
	if err := run(); err != nil {
		slog.Error("bookingd exited", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()
	log := observability.NewLogger(cfg.LogLevel)
	slog.SetDefault(log)
	metrics := observability.NewMetrics()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	repo, closeRepo, err := buildRepository(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer closeRepo()

	svc := usecase.NewService(repo, sys.Clock{}, sys.UUIDGenerator{}, log)

	grpcServer := grpc.NewServer(grpc.ChainUnaryInterceptor(metrics.UnaryInterceptor()))
	bookingv1.RegisterBookingServiceServer(grpcServer, grpcsrv.New(svc))
	reflection.Register(grpcServer)

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.GRPCAddr, err)
	}
	metricsSrv := &http.Server{Addr: cfg.MetricsAddr, Handler: metricsMux(metrics)}

	errCh := make(chan error, 2)
	go func() {
		log.Info("gRPC server listening", slog.String("addr", cfg.GRPCAddr), slog.String("backend", cfg.Backend))
		errCh <- grpcServer.Serve(lis)
	}()
	go func() {
		log.Info("metrics server listening", slog.String("addr", cfg.MetricsAddr))
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		log.Info("shutdown signal received")
	case err := <-errCh:
		return err
	}

	grpcServer.GracefulStop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return metricsSrv.Shutdown(shutdownCtx)
}

func metricsMux(m *observability.Metrics) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", m.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}

func buildRepository(ctx context.Context, cfg config.Config, log *slog.Logger) (usecase.Repository, func(), error) {
	switch cfg.Backend {
	case "postgres":
		if cfg.PostgresDSN == "" {
			return nil, nil, errors.New("BOOKING_POSTGRES_DSN is required for the postgres backend")
		}
		pool, err := pgxpool.New(ctx, cfg.PostgresDSN)
		if err != nil {
			return nil, nil, fmt.Errorf("connect postgres: %w", err)
		}
		log.Info("using postgres backend")
		return postgres.New(pool), pool.Close, nil
	default:
		log.Info("using in-memory backend")
		return memory.NewStore(), func() {}, nil
	}
}
