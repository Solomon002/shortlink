package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newTestServer() http.Handler {
	s := &server{links: newMemoryStore()}
	return s.routes()
}

func post(h http.Handler, path, address string) *httptest.ResponseRecorder {
	form := url.Values{"url": {address}}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestShortenThenRedirect(t *testing.T) {
	h := newTestServer()

	rec := post(h, "/shorten", "https://example.com/some/long/page")
	if rec.Code != http.StatusOK {
		t.Fatalf("shorten: got status %d, want 200", rec.Code)
	}
	path := strings.TrimSpace(rec.Body.String())

	rec = get(h, path)
	if rec.Code != http.StatusFound {
		t.Fatalf("redirect: got status %d, want 302", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "https://example.com/some/long/page" {
		t.Fatalf("redirect: got Location %q", got)
	}
}

func TestShortenRejectsBadAddresses(t *testing.T) {
	h := newTestServer()

	tooLong := "https://example.com/" + strings.Repeat("a", 3000)
	for _, bad := range []string{"", "example.com", "ftp://example.com", "javascript:alert(1)", "https://", tooLong} {
		if rec := post(h, "/shorten", bad); rec.Code != http.StatusBadRequest {
			t.Errorf("%.30q: got status %d, want 400", bad, rec.Code)
		}
	}
}

func TestUnknownCodeIsNotFound(t *testing.T) {
	h := newTestServer()

	for _, path := range []string{"/nope12", "/stats/nope12"} {
		if rec := get(h, path); rec.Code != http.StatusNotFound {
			t.Errorf("%s: got status %d, want 404", path, rec.Code)
		}
	}
}

func TestHomePageShowsTheForm(t *testing.T) {
	h := newTestServer()

	rec := get(h, "/")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<form") {
		t.Fatalf("home: got %d %q", rec.Code, rec.Body.String())
	}
}

func TestHomePageShortensALink(t *testing.T) {
	h := newTestServer()

	rec := post(h, "/", "https://example.com/from/the/page")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Your short link") {
		t.Fatalf("got %d %q", rec.Code, body)
	}
	if !strings.Contains(body, "http://example.com/") {
		t.Fatalf("the short link should start with the site address: %q", body)
	}
}

func TestHomePageRejectsABadAddress(t *testing.T) {
	h := newTestServer()

	rec := post(h, "/", "not-an-address")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "give a full web address") {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestHomePageEscapesWhatItPrints(t *testing.T) {
	h := newTestServer()

	rec := post(h, "/", `https://example.com/"><script>alert(1)</script>`)
	if strings.Contains(rec.Body.String(), "<script>alert(1)</script>") {
		t.Fatalf("the page printed an unescaped script tag: %q", rec.Body.String())
	}
}

func TestBaseURLSettingIsUsed(t *testing.T) {
	s := &server{links: newMemoryStore(), base: "https://sho.rt"}
	rec := post(s.routes(), "/", "https://example.com/page")
	if !strings.Contains(rec.Body.String(), "https://sho.rt/") {
		t.Fatalf("got %q", rec.Body.String())
	}
}

func TestClicksAreCounted(t *testing.T) {
	h := newTestServer()

	path := strings.TrimSpace(post(h, "/shorten", "https://example.com/counted").Body.String())

	if body := get(h, "/stats"+path).Body.String(); !strings.Contains(body, "clicks: 0") {
		t.Fatalf("a new link should have 0 clicks: %q", body)
	}
	get(h, path)
	get(h, path)
	body := get(h, "/stats"+path).Body.String()
	if !strings.Contains(body, "clicks: 2") || !strings.Contains(body, "target: https://example.com/counted") {
		t.Fatalf("got %q", body)
	}
}