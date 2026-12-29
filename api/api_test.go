package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type fakeDB struct {
	pingErr error
	gotCtx  context.Context
}

func (f *fakeDB) PingContext(ctx context.Context) error {
	f.gotCtx = ctx
	return f.pingErr
}

func (*fakeDB) Close() error { return nil }

func TestLiveness(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		cancelCtx bool
	}{
		{name: "ok"},
		{name: "ignores canceled request context", cancelCtx: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			if tt.cancelCtx {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}

			req := httptest.NewRequest(http.MethodGet, "/livez", http.NoBody).WithContext(ctx)
			rec := httptest.NewRecorder()

			Liveness()(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if got, want := rec.Body.String(), "alive\n"; got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
		})
	}
}

func TestReadiness(t *testing.T) {
	t.Parallel()

	errPing := errors.New("db down")

	tests := []struct {
		name       string
		pingErr    error
		cancelCtx  bool
		wantStatus int
		wantBody   string
	}{
		{
			name:       "ready",
			wantStatus: http.StatusOK,
			wantBody:   "ready\n",
		},
		{
			name:       "db error",
			pingErr:    errPing,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "db unavailable\n",
		},
		{
			name:       "canceled request context",
			pingErr:    context.Canceled,
			cancelCtx:  true,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "db unavailable\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			if tt.cancelCtx {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}

			db := &fakeDB{pingErr: tt.pingErr}
			req := httptest.NewRequest(http.MethodGet, "/readyz", http.NoBody).WithContext(ctx)
			rec := httptest.NewRecorder()

			Readiness(db)(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			body := rec.Body.String()
			if body != tt.wantBody {
				t.Errorf("body = %q, want %q", body, tt.wantBody)
			}
			if strings.Contains(body, errPing.Error()) {
				t.Errorf("body leaked internal error: %q", body)
			}
			if db.gotCtx == nil {
				t.Fatal("PingContext was not called")
			}
			if _, ok := db.gotCtx.Deadline(); !ok {
				t.Error("PingContext context has no deadline")
			}
			if tt.cancelCtx && !errors.Is(db.gotCtx.Err(), context.Canceled) {
				t.Errorf("PingContext ctx.Err() = %v, want %v", db.gotCtx.Err(), context.Canceled)
			}
		})
	}
}

type blockingDB struct{}

func (blockingDB) PingContext(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func (blockingDB) Close() error { return nil }

func TestReadinessTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/readyz", http.NoBody)

		done := make(chan struct{})
		go func() {
			defer close(done)
			Readiness(blockingDB{})(rec, req)
		}()

		// Fake clock: 3s trôi qua tức thì, timeout 2s của handler kích hoạt.
		synctest.Sleep(3 * time.Second)
		<-done

		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
		if got, want := rec.Body.String(), "db unavailable\n"; got != want {
			t.Errorf("body = %q, want %q", got, want)
		}
	})
}
