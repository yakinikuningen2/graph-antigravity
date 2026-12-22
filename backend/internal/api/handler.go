package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"graph-tag/internal/db"
	"graph-tag/internal/game"
)

func NewRouter(store *db.Store, engine *game.Engine, allowedOrigins []string) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Get("/ws", func(w http.ResponseWriter, r *http.Request) {
		game.ServeWS(engine, w, r)
	})

	r.Route("/api", func(r chi.Router) {
		r.Get("/rounds", func(w http.ResponseWriter, r *http.Request) {
			if store == nil {
				writeJSON(w, http.StatusOK, []any{})
				return
			}
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			rounds, err := store.ListRounds(r.Context(), limit)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, rounds)
		})

		r.Get("/rounds/{id}", func(w http.ResponseWriter, r *http.Request) {
			if store == nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "database unavailable"})
				return
			}
			id, err := strconv.Atoi(chi.URLParam(r, "id"))
			if err != nil || id <= 0 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid round id"})
				return
			}
			detail, err := store.GetRoundDetail(r.Context(), id)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "round not found"})
				return
			}
			writeJSON(w, http.StatusOK, detail)
		})
	})

	return r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
