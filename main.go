package main

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var errBadAddress = errors.New("give a full web address, like https://example.com")

type server struct {
	links linkStore
	// base is the public address of the site, such as https://shortlink.rumptycloud.app.
	// When empty, it is worked out from each request.
	base string
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("POST /{$}", s.homeSubmit)
	mux.HandleFunc("POST /shorten", s.shorten)
	mux.HandleFunc("GET /stats/{code}", s.stats)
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

	s := &server{links: links, base: strings.TrimRight(os.Getenv("BASE_URL"), "/")}

	log.Println("listening on port " + port)
	log.Fatal(http.ListenAndServe(":"+port, s.routes()))
}

// create checks the address and saves it, returning the new code.
func (s *server) create(ctx context.Context, target string) (string, error) {
	u, err := url.ParseRequestURI(target)
	if err != nil || len(target) > 2048 || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errBadAddress
	}
	return s.links.add(ctx, target)
}

// baseURL is the public address of the site, without a trailing slash.
func (s *server) baseURL(r *http.Request) string {
	if s.base != "" {
		return s.base
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// shorten is the plain-text version, handy for curl.
func (s *server) shorten(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)

	code, err := s.create(r.Context(), r.FormValue("url"))
	if errors.Is(err, errBadAddress) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		log.Println("shorten:", err)
		http.Error(w, "something went wrong, try again", http.StatusInternalServerError)
		return
	}
	fmt.Fprintf(w, "/%s\n", code)
}

func (s *server) redirect(w http.ResponseWriter, r *http.Request) {
	target, ok, err := s.links.visit(r.Context(), r.PathValue("code"))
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

func (s *server) stats(w http.ResponseWriter, r *http.Request) {
	l, ok, err := s.links.stats(r.Context(), r.PathValue("code"))
	if err != nil {
		log.Println("stats:", err)
		http.Error(w, "something went wrong, try again", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	fmt.Fprintf(w, "code: %s\ntarget: %s\nclicks: %d\n", l.Code, l.Target, l.Clicks)
}

// pageData is what the web page needs to show.
type pageData struct {
	Error    string
	ShortURL string
	StatsURL string
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, pageData{})
}

// homeSubmit handles the form on the web page.
func (s *server) homeSubmit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)

	code, err := s.create(r.Context(), r.FormValue("url"))
	if errors.Is(err, errBadAddress) {
		render(w, http.StatusBadRequest, pageData{Error: err.Error()})
		return
	}
	if err != nil {
		log.Println("homeSubmit:", err)
		render(w, http.StatusInternalServerError, pageData{Error: "something went wrong, try again"})
		return
	}

	base := s.baseURL(r)
	render(w, http.StatusOK, pageData{
		ShortURL: base + "/" + code,
		StatsURL: base + "/stats/" + code,
	})
}

func render(w http.ResponseWriter, status int, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := page.Execute(w, data); err != nil {
		log.Println("render:", err)
	}
}

// html/template escapes everything it prints, so an address can't inject HTML.
var page = template.Must(template.New("page").Parse(pageHTML))

const pageHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>shortlink</title>
<style>
  body { font-family: system-ui, sans-serif; max-width: 34rem; margin: 3rem auto; padding: 0 1rem; line-height: 1.5; }
  input[type=url] { width: 100%; padding: .6rem; font-size: 1rem; box-sizing: border-box; }
  button { margin-top: .6rem; padding: .6rem 1.2rem; font-size: 1rem; cursor: pointer; }
  .error { color: #b00020; }
  .result { background: #eef6ee; padding: .8rem 1rem; border-radius: .4rem; }
</style>
</head>
<body>
<h1>shortlink</h1>
<p>Paste a long web address and get a short one.</p>
<form method="post" action="/">
  <input type="url" name="url" placeholder="https://example.com/a/very/long/address" required>
  <button type="submit">Shorten</button>
</form>
{{if .Error}}<p class="error">{{.Error}}</p>{{end}}
{{if .ShortURL}}
<p class="result">Your short link: <a href="{{.ShortURL}}">{{.ShortURL}}</a><br>
<a href="{{.StatsURL}}">See how many clicks it has had</a></p>
{{end}}
</body>
</html>
`