package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newTestServer() http.Handler {
	s := &server{links: newStore()}
	return s.routes()
}

func postShorten(h http.Handler, address string) *httptest.ResponseRecorder {
	form := url.Values{"url": {address}}
	req := httptest.NewRequest(http.MethodPost, "/shorten", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestShortenThenRedirect(t *testing.T) {
	h := newTestServer()

	rec := postShorten(h, "https://example.com/some/long/page")
	if rec.Code != http.StatusOK {
		t.Fatalf("shorten: got status %d, want 200", rec.Code)
	}
	path := strings.TrimSpace(rec.Body.String())

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("redirect: got status %d, want 302", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "https://example.com/some/long/page" {
		t.Fatalf("redirect: got Location %q", got)
	}
}

func TestShortenRejectsBadAddresses(t *testing.T) {
	h := newTestServer()

	for _, bad := range []string{"", "example.com", "ftp://example.com", "javascript:alert(1)", "https://"} {
		if rec := postShorten(h, bad); rec.Code != http.StatusBadRequest {
			t.Errorf("%q: got status %d, want 400", bad, rec.Code)
		}
	}
}

func TestUnknownCodeIsNotFound(t *testing.T) {
	h := newTestServer()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nope12", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got status %d, want 404", rec.Code)
	}
}

func TestHomeStillWorks(t *testing.T) {
	h := newTestServer()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "shortlink is running") {
		t.Fatalf("home: got %d %q", rec.Code, rec.Body.String())
	}
}