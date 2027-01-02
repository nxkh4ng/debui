package api

import (
	"errors"
	"net/http"

	"github.com/nxkh4ng/debui/database"
)

func TableSchema(db database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		table := r.PathValue("table")

		schema, err := db.GetTableSchema(r.Context(), table)
		if errors.Is(err, database.ErrTableNotFound) {
			writeError(w, "table not found", http.StatusNotFound)
			return
		}
		if writeContextError(w, err) {
			return
		}
		if err != nil {
			writeError(w, "failed to get table schema", http.StatusInternalServerError)
			return
		}

		writeJSON(w, schema, http.StatusOK)
	}
}
