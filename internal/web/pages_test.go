package web

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHomePage(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	testRouter(fakePinger{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want %q", got, "no-store")
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want %q", got, "nosniff")
	}

	body := rec.Body.String()
	for _, want := range []string{
		"<!doctype html>",
		"Everyday pieces.",
		"Distinctive presence.",
		`href="/assets/app.css"`,
		`href="/women"`,
		`href="/men"`,
		"Contemporary Nigerian casualwear.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("home page does not contain %q", want)
		}
	}

	for _, secret := range []string{"DATABASE_URL", "postgres://", "postgresql://", "supabase"} {
		if strings.Contains(body, secret) {
			t.Errorf("home page leaks %q", secret)
		}
	}
}

func TestCollectionPages(t *testing.T) {
	for _, tt := range []struct {
		path string
		name string
	}{
		{path: "/women", name: "Women"},
		{path: "/men", name: "Men"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)

			testRouter(fakePinger{}).ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Errorf("Content-Type = %q", got)
			}

			body := rec.Body.String()
			for _, want := range []string{
				"<h1",
				tt.name,
				"is being prepared",
				`aria-current="page"`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("%s does not contain %q", tt.path, want)
				}
			}
		})
	}
}

func TestProjectFilesAreNotServed(t *testing.T) {
	router := testRouter(fakePinger{})

	for _, path := range []string{"/go.mod", "/.env", "/internal/web/views/home.templ"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, path, nil)

			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
			}
			if strings.Contains(rec.Body.String(), "module github.com") {
				t.Error("response exposes Go module contents")
			}
			if strings.Contains(rec.Body.String(), "DATABASE_URL") {
				t.Error("response exposes environment configuration")
			}
		})
	}
}

type failingComponent struct{}

func (failingComponent) Render(context.Context, io.Writer) error {
	return errors.New("template exploded")
}

func TestRenderPageFailureReturns500(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := &handlers{logger: logger}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	h.renderPage(rec, req, http.StatusOK, failingComponent{})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if rec.Body.String() != "Internal Server Error\n" {
		t.Errorf("body = %q", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "template exploded") {
		t.Error("response leaks the underlying template error")
	}
}
