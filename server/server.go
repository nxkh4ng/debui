package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/nxkh4ng/debui/api"
	"github.com/nxkh4ng/debui/database"
)

const (
	dbQueryTimeout  = 10 * time.Second
	shutdownTimeout = 30 * time.Second

	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
)

type Server struct {
	srv             *http.Server
	shutdownTimeout time.Duration
}

func New(addr string, db database.DB) *Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", api.Liveness())
	mux.HandleFunc("GET /readyz", api.Readiness(db))

	apiMux := http.NewServeMux()
	apiMux.HandleFunc("GET /api/tables", api.Tables(db))
	apiMux.HandleFunc("GET /api/tables/{table}/schema", api.TableSchema(db))
	apiMux.HandleFunc("GET /api/tables/{table}/rows", api.TableRows(db))

	mux.Handle("/api/", withTimeout(dbQueryTimeout)(apiMux))

	return &Server{
		srv: &http.Server{
			Addr:              addr,
			Handler:           mux,
			ReadHeaderTimeout: readHeaderTimeout,
			ReadTimeout:       readTimeout,
			WriteTimeout:      writeTimeout,
			IdleTimeout:       idleTimeout,
		},
		shutdownTimeout: shutdownTimeout,
	}
}

func (s *Server) RunAndShutdown(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.srv.Addr)
	if err != nil {
		return err
	}

	errCh := make(chan error, 1)
	go func() {
		err := s.srv.Serve(ln)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
	defer cancel()
	if err := s.srv.Shutdown(shutdownCtx); err != nil {
		_ = s.srv.Close()
		return err
	}

	return <-errCh
}
