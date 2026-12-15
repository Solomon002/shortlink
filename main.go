package main

import (
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"sync"
)

const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// store keeps every short code and the address it points to.
type store struct {
	mu    sync.Mutex
	links map[string]string
}

func newStore() *store {
	return &store{links: map[string]string{}}
}

// add saves target under a new random code and returns the code.
func (s *store) add(target string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	for {
		code := randomCode(6)
		if _, taken := s.links[code]; !taken {
			s.links[code] = target
			return code
		}
	}
}

// get returns the address saved under code, and whether it exists.
func (s *store) get(code string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	target, ok := s.links[code]
	return target, ok
}

func randomCode(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[rand.IntN(len(alphabet))]
	}
	return string(b)
}

type server struct {
	links *store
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

	s := &server{links: newStore()}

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

	code := s.links.add(target)
	fmt.Fprintf(w, "/%s\n", code)
}

func (s *server) redirect(w http.ResponseWriter, r *http.Request) {
	target, ok := s.links.get(r.PathValue("code"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}