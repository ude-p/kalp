package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ude-p/kalp/internal/api/handlers"
	"github.com/ude-p/kalp/internal/api/middleware"
	"github.com/ude-p/kalp/internal/loki"
)

const (
	listenAddr      = ":8090"
	shutdownTimeout = 5 * time.Second
)

type Server struct {
	handler *handlers.Handler
	auth    *middleware.Authorizer
}

func NewServer(client client.Client, reader client.Reader, lokiURL string) *Server {
	return &Server{
		handler: handlers.New(client, reader, loki.NewClient(lokiURL)),
		auth:    middleware.NewAuthorizer(client),
	}
}

func (*Server) NeedLeaderElection() bool {
	return false
}

func (s *Server) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.Handle(
		"POST /v1/namespaces/{namespace}/applications/{name}/secrets/decrypt",
		s.auth.Authorize(middleware.DecryptAccess, http.HandlerFunc(s.handler.DecryptSecrets)),
	)
	mux.Handle(
		"POST /v1/namespaces/{namespace}/application-keys",
		s.auth.Authorize(middleware.CreateApplicationAccess, http.HandlerFunc(s.handler.EnsureApplicationKey)),
	)
	mux.Handle(
		"GET /v1/namespaces/{namespace}/applications/{name}/logs",
		s.auth.Authorize(middleware.ReadApplicationAccess, http.HandlerFunc(s.handler.Logs)),
	)

	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", listenAddr, err)
	}

	httpServer := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		err := httpServer.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown API server: %w", err)
		}
		return <-errCh
	case err := <-errCh:
		return err
	}
}
