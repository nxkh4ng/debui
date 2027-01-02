package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nxkh4ng/debui/database"
)

type blockingRowsDB struct {
	*fakeDB
}

func (b *blockingRowsDB) GetTableRows(
	ctx context.Context,
	_ string,
	_, _ int,
) (database.TableRows, error) {
	<-ctx.Done()
	return database.TableRows{}, ctx.Err()
}

func TestTableRowsTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &blockingRowsDB{fakeDB: &fakeDB{}}
		s := New("", db)

		req := httptest.NewRequest(http.MethodGet, "/api/tables/users/rows", http.NoBody)
		rec := httptest.NewRecorder()

		done := make(chan struct{})
		go func() {
			defer close(done)
			s.srv.Handler.ServeHTTP(rec, req)
		}()

		synctest.Sleep(dbQueryTimeout + time.Second)
		<-done

		if rec.Code != http.StatusGatewayTimeout {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusGatewayTimeout)
		}
		if got, want := rec.Body.String(), `{"error":"query timeout"}`; got != want {
			t.Errorf("body = %q, want %q", got, want)
		}
		if got, want := rec.Header().Get("Content-Type"), "application/json"; got != want {
			t.Errorf("Content-Type = %q, want %q", got, want)
		}
	})
}
