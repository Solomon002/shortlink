package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"
)

type server struct {
	links linkStore
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", home)
	mux.HandleFunc("POST /shorten", s.shorten)
	mux.HandleFunc("GET /{code}", s.redirect)
	return mux
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	var links linkStore = newMemoryStore()
	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		store, err := newPostgresStore(ctx, databaseURL)
		cancel()
		if err != nil {
			log.Fatal(err)
		}
		links = store
		log.Println("saving links in Postgres")
	} else {
		log.Println("DATABASE_URL is not set: keeping links in memory")
	}

	s := &server{links: links}

	log.Println("listening on port " + port)
	log.Fatal(http.ListenAndServe(":"+port, s.routes()))
}

func home(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "shortlink is running")
}

func (s *server) shorten(w http.ResponseWriter, r *http.Request) {
	target := r.FormValue("url")

	u, err := url.ParseRequestURI(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		http.Error(w, "give a full web address, like https://example.com", http.StatusBadRequest)
		return
	}

	code, err := s.links.add(r.Context(), target)
	if err != nil {
		log.Println("shorten:", err)
		http.Error(w, "something went wrong, try again", http.StatusInternalServerError)
		return
	}
	fmt.Fprintf(w, "/%s\n", code)
}

func (s *server) redirect(w http.ResponseWriter, r *http.Request) {
	target, ok, err := s.links.get(r.Context(), r.PathValue("code"))
	if err != nil {
		log.Println("redirect:", err)
		http.Error(w, "something went wrong, try again", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}