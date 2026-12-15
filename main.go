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
  :root {
    --bg: #f4f5fb;
    --card: #ffffff;
    --text: #1b2233;
    --muted: #667085;
    --line: #cfd5e3;
    --accent: #4f46e5;
    --accent-hover: #4338ca;
    --ok-bg: #ecfdf3;
    --ok-line: #a6f4c5;
    --error: #b42318;
  }
  @media (prefers-color-scheme: dark) {
    :root {
      --bg: #0e1220;
      --card: #171d2e;
      --text: #e8ecf5;
      --muted: #9aa4ba;
      --line: #33405c;
      --accent: #818cf8;
      --accent-hover: #6366f1;
      --ok-bg: #0f2a1e;
      --ok-line: #1f6b44;
      --error: #f97066;
    }
  }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    min-height: 100vh;
    display: grid;
    place-items: center;
    padding: 1.5rem;
    background: var(--bg);
    color: var(--text);
    font-family: system-ui, -apple-system, "Segoe UI", sans-serif;
    line-height: 1.5;
  }
  main {
    width: 100%;
    max-width: 34rem;
    padding: 2rem;
    background: var(--card);
    border-radius: 1rem;
    box-shadow: 0 10px 30px rgba(16, 24, 40, 0.10);
  }
  h1 { margin: 0 0 0.25rem; font-size: 1.9rem; letter-spacing: -0.02em; }
  .subtitle { margin: 0 0 1.5rem; color: var(--muted); }
  form { display: flex; flex-wrap: wrap; gap: 0.6rem; }
  input[type=url] {
    flex: 1 1 14rem;
    padding: 0.75rem 1rem;
    font-size: 1rem;
    color: inherit;
    background: transparent;
    border: 1px solid var(--line);
    border-radius: 0.6rem;
  }
  input[type=url]:focus { outline: 2px solid var(--accent); outline-offset: 1px; }
  button {
    padding: 0.75rem 1.4rem;
    font-size: 1rem;
    font-weight: 600;
    color: #fff;
    background: var(--accent-hover);
    border: 0;
    border-radius: 0.6rem;
    cursor: pointer;
  }
  button:hover { background: var(--accent); }
  .error { margin: 1rem 0 0; color: var(--error); font-weight: 600; }
  .result {
    margin: 1.25rem 0 0;
    padding: 1rem 1.1rem;
    background: var(--ok-bg);
    border: 1px solid var(--ok-line);
    border-radius: 0.6rem;
    word-break: break-all;
  }
  .result a { color: var(--accent); }
  .result .short { display: block; margin: 0.15rem 0 0.5rem; font-size: 1.15rem; font-weight: 600; }
  .result .stats { font-size: 0.9rem; }
</style>
</head>
<body>
<main>
<h1>shortlink</h1>
<p class="subtitle">Paste a long web address and get a short one.</p>
<form method="post" action="/">
  <input type="url" name="url" placeholder="https://example.com/a/very/long/address" required>
  <button type="submit">Shorten</button>
</form>
{{if .Error}}<p class="error">{{.Error}}</p>{{end}}
{{if .ShortURL}}
<div class="result">
  <div>Your short link:</div>
  <a class="short" href="{{.ShortURL}}">{{.ShortURL}}</a>
  <a class="stats" href="{{.StatsURL}}">See how many clicks it has had</a>
</div>
{{end}}
</main>
</body>
</html>
`