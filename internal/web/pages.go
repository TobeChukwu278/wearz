package web

import (
	"bytes"
	"context"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/TobeChukwu278/wearz.git/internal/web/views"
)

// component is the small surface the handlers need from a rendered view. Templ
// components satisfy it without the HTTP layer depending on templ itself.
type component interface {
	Render(ctx context.Context, w io.Writer) error
}

func (h *handlers) home(w http.ResponseWriter, r *http.Request) {
	h.renderPage(w, r, http.StatusOK, views.HomePage())
}

func (h *handlers) women(w http.ResponseWriter, r *http.Request) {
	h.renderPage(w, r, http.StatusOK, views.CollectionPage(views.Collection{
		Name:      "Women",
		Slug:      "women",
		Intro:     "The women's collection is being prepared. WEARZ brings an editorial eye to affordable casualwear, and the first pieces will be shown here as they are ready.",
		OtherName: "men's",
		OtherSlug: "men",
	}))
}

func (h *handlers) men(w http.ResponseWriter, r *http.Request) {
	h.renderPage(w, r, http.StatusOK, views.CollectionPage(views.Collection{
		Name:      "Men",
		Slug:      "men",
		Intro:     "The men's collection is being prepared. WEARZ brings an editorial eye to affordable casualwear, and the first pieces will be shown here as they are ready.",
		OtherName: "women's",
		OtherSlug: "women",
	}))
}

// renderPage renders a view into a buffer first, so a template failure can
// still produce a clean 500 response instead of a partially written page.
func (h *handlers) renderPage(w http.ResponseWriter, r *http.Request, status int, view component) {
	var body bytes.Buffer
	if err := view.Render(r.Context(), &body); err != nil {
		h.logger.ErrorContext(r.Context(), "render page failed",
			"request_id", middleware.GetReqID(r.Context()),
			"path", r.URL.Path,
			"error", err,
		)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write(body.Bytes())
}
