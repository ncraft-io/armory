package handlers

import (
	"embed"
	"io/fs"
	"net/http"

	"github.com/gorilla/mux"
)

//go:embed console/*
var consoleFiles embed.FS

// RegisterHTTPHandlers serves only the static shell. All data and mutations
// use the generated, authenticated transports on the same origin.
func (s *authingServer) RegisterHTTPHandlers(r *mux.Router) {
	files, _ := fs.Sub(consoleFiles, "console")
	static := http.StripPrefix("/armory/iam/", http.FileServer(http.FS(files)))
	r.PathPrefix("/armory/iam/").Methods("GET", "HEAD").HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		static.ServeHTTP(w, r)
	})
}
