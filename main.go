package main

import (
	"log"
	"net/http"
)

func main() {
	dir := http.Dir(".")
	mux := http.NewServeMux()

	srv := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	handler := http.FileServer(dir)
	mux.Handle("/app/", http.StripPrefix("/app", handler))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	log.Printf("Serving on port:8080")
	log.Fatal(srv.ListenAndServe())
}
