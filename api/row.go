package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/nxkh4ng/debui/database"
)

const (
	defaultRowsLimit = 100
	maxRowsLimit     = 1000
)

func TableRows(db database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		table := r.PathValue("table")

		limit := defaultRowsLimit
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > maxRowsLimit {
				writeError(w, "invalid limit", http.StatusBadRequest)
				return
			}
			limit = n
		}

		offset := 0
		if raw := r.URL.Query().Get("offset"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				writeError(w, "invalid offset", http.StatusBadRequest)
				return
			}
			offset = n
		}

		rows, err := db.GetTableRows(r.Context(), table, limit, offset)
		if errors.Is(err, database.ErrTableNotFound) {
			writeError(w, "table not found", http.StatusNotFound)
			return
		}
		if writeContextError(w, err) {
			return
		}
		if err != nil {
			writeError(w, "failed to get table rows", http.StatusInternalServerError)
			return
		}

		writeJSON(w, rows, http.StatusOK)
	}
}
