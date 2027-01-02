package api

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"time"

	"github.com/nxkh4ng/debui/database"
)

func Liveness() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, "alive", http.StatusOK)
	}
}

func Readiness(db database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			writeError(w, "db unavailable", http.StatusServiceUnavailable)
			return
		}

		writeJSON(w, "ready", http.StatusOK)
	}
}

func writeJSON(w http.ResponseWriter, v any, statusCode int) {
	out, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "failed to encode json", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, _ = w.Write(out)
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, msg string, statusCode int) {
	writeJSON(w, errorResponse{Error: msg}, statusCode)
}

// statusClientClosedRequest is the de facto nginx convention
// for a request canceled by the client.
// net/http has no constant for this.
const statusClientClosedRequest = 499

func writeContextError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, "query timeout", http.StatusGatewayTimeout)
		return true
	case errors.Is(err, context.Canceled):
		writeError(w, "request canceled", statusClientClosedRequest)
		return true
	default:
		return false
	}
}
