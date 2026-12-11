package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAssetDelivery(t *testing.T) {
	handler := newAssetServer()

	tests := []struct {
		name        string
		path        string
		contentType string
		wantMagic   string
	}{
		{
			name:        "compiled stylesheet",
			path:        "/assets/app.css",
			contentType: "text/css; charset=utf-8",
			wantMagic:   "@font-face",
		},
		{
			name:        "display font",
			path:        "/assets/fonts/fraunces-latin.woff2",
			contentType: "font/woff2",
			wantMagic:   "wOF2",
		},
		{
			name:        "interface font",
			path:        "/assets/fonts/manrope-latin.woff2",
			contentType: "font/woff2",
			wantMagic:   "wOF2",
		},
		{
			name:        "favicon",
			path:        "/assets/favicon.svg",
			contentType: "image/svg+xml",
			wantMagic:   "<svg",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if got := rec.Header().Get("Content-Type"); got != tt.contentType {
				t.Errorf("Content-Type = %q, want %q", got, tt.contentType)
			}
			if got := rec.Header().Get("Cache-Control"); got != "public, max-age=86400" {
				t.Errorf("Cache-Control = %q", got)
			}
			if rec.Header().Get("ETag") == "" {
				t.Error("ETag is empty")
			}
			if !strings.HasPrefix(rec.Body.String(), tt.wantMagic) {
				t.Errorf("body does not start with %q", tt.wantMagic)
			}
		})
	}
}

func TestAssetConditionalRequest(t *testing.T) {
	handler := newAssetServer()

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/assets/app.css", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d, want %d", first.Code, http.StatusOK)
	}
	etag := first.Header().Get("ETag")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/assets/app.css", nil)
	req.Header.Set("If-None-Match", etag)

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotModified)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("304 response has a body of %d bytes", rec.Body.Len())
	}
}

func TestAssetHeadRequest(t *testing.T) {
	handler := newAssetServer()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodHead, "/assets/app.css", nil)

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("HEAD response has a body of %d bytes", rec.Body.Len())
	}
}

func TestAssetErrors(t *testing.T) {
	handler := newAssetServer()

	t.Run("missing asset", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/missing.css", nil))

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("directory request", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/", nil))

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("path traversal", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/../go.mod", nil))

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
		if strings.Contains(rec.Body.String(), "module github.com") {
			t.Error("traversal response exposes Go module contents")
		}
	})

	t.Run("unsupported method", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/assets/app.css", nil))

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
		if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
			t.Errorf("Allow = %q, want %q", got, "GET, HEAD")
		}
	})
}

func TestAssetsAreRoutedThroughChi(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/assets/app.css", nil)

	testRouter(fakePinger{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/css; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
}
