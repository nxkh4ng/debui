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

type Server struct {
	srv *http.Server
}

func New(addr string, db database.DB) *Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", api.Liveness())
	mux.HandleFunc("GET /readyz", api.Readiness(db))

	mux.HandleFunc("GET /api/tables", api.Tables(db))
	mux.HandleFunc("GET /api/tables/{table}/schema", api.TableSchema(db))
	mux.HandleFunc("GET /api/tables/{table}/rows", api.TableRows(db))

	return &Server{
		srv: &http.Server{
			Addr:    addr,
			Handler: mux,
		},
	}
}

func (s *Server) RunAndShutdown(ctx context.Context, shutdownTimeout time.Duration) error {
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

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := s.srv.Shutdown(shutdownCtx); err != nil {
		_ = s.srv.Close()
		return err
	}

	return <-errCh
}
