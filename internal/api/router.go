package api

import "net/http"

func NewRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/users", notImplemented)
	mux.HandleFunc("GET /api/v1/users/{userID}/balance", notImplemented)
	mux.HandleFunc("POST /api/v1/users/{userID}/topups", notImplemented)
	mux.HandleFunc("POST /api/v1/users/{userID}/transactions", notImplemented)
	mux.HandleFunc("GET /api/v1/users/{userID}/transactions", notImplemented)
	return mux
}

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "not implemented", http.StatusNotImplemented)
}
