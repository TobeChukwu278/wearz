package web

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

// embeddedStatic contains the production stylesheet, fonts, and favicon. The
// compiled files are committed so a deploy never needs Node.js or Tailwind.
//
//go:embed static
var embeddedStatic embed.FS

// newAssetServer serves the embedded static assets under /assets/. Asset bytes
// and validators are prepared once, at startup, so requests do no filesystem
// work and every response gets the same content type and cache policy.
func newAssetServer() http.Handler {
	sub, err := fs.Sub(embeddedStatic, "static")
	if err != nil {
		panic("web: embedded static directory is unavailable: " + err.Error())
	}

	assets := make(map[string]asset)
	err = fs.WalkDir(sub, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}

		data, readErr := fs.ReadFile(sub, name)
		if readErr != nil {
			return readErr
		}

		sum := sha256.Sum256(data)
		assets[name] = asset{
			name:        name,
			data:        data,
			etag:        `"` + hex.EncodeToString(sum[:]) + `"`,
			contentType: contentTypeFor(name),
		}
		return nil
	})
	if err != nil {
		panic("web: could not load embedded assets: " + err.Error())
	}

	return &assetServer{assets: assets}
}

type asset struct {
	name        string
	data        []byte
	etag        string
	contentType string
}

type assetServer struct {
	assets map[string]asset
}

func (s *assetServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	name := path.Clean(strings.TrimPrefix(r.URL.Path, "/assets/"))
	if !fs.ValidPath(name) || name == "." {
		http.NotFound(w, r)
		return
	}

	file, ok := s.assets[name]
	if !ok {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", file.contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("ETag", file.etag)
	w.Header().Set("X-Content-Type-Options", "nosniff")

	http.ServeContent(w, r, file.name, time.Time{}, bytes.NewReader(file.data))
}

func contentTypeFor(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".css":
		return "text/css; charset=utf-8"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".svg":
		return "image/svg+xml"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".ico":
		return "image/x-icon"
	}

	if contentType := mime.TypeByExtension(path.Ext(name)); contentType != "" {
		return contentType
	}
	return "application/octet-stream"
}
