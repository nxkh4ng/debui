package api

import (
	"net/http"

	"github.com/nxkh4ng/debui/database"
)

func Tables(db database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tables, err := db.ListAllTables(r.Context())
		if writeContextError(w, err) {
			return
		}
		if err != nil {
			writeError(w, "failed to list tables", http.StatusInternalServerError)
			return
		}

		writeJSON(w, tables, http.StatusOK)
	}
}
