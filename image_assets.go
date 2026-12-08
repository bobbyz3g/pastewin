package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"pastewin/internal/history"
)

// Only record IDs are accepted; this route never exposes arbitrary disk paths.
// It runs inside Wails' WebView asset handler, not a separate listening server.
func (s *ClipboardService) imageAssets(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.URL.Path == "/" || r.URL.Path == "/index.html") && r.Method == http.MethodGet && s.store != nil {
			s.serveBootstrappedIndex(w, r, next)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/source-icon/") {
			s.sourceIcon(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/history-image/") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/history-image/"), "/")
		if len(parts) != 2 || (parts[1] != "thumbnail.png" && parts[1] != "image.png") {
			http.NotFound(w, r)
			return
		}
		id, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || id <= 0 {
			http.NotFound(w, r)
			return
		}
		if s.store == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		data, err := s.store.Image(id, parts[1] == "thumbnail.png")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	})
}

func (s *ClipboardService) sourceIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	key := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/source-icon/"), ".png")
	if _, err := hex.DecodeString(key); err != nil || len(key) != 64 || !strings.HasSuffix(r.URL.Path, ".png") {
		http.NotFound(w, r)
		return
	}
	if s.store == nil || s.icons == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	path, err := s.store.SourcePath(key)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	data := s.icons.Get(ctx, key, path)
	if len(data) == 0 {
		slog.Info("source_icon_default", "source_key", key)
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}

type startupBootstrap struct {
	Language string       `json:"language"`
	Status   Status       `json:"status"`
	Page     history.Page `json:"page"`
}

type bufferedResponse struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (b *bufferedResponse) Header() http.Header         { return b.header }
func (b *bufferedResponse) WriteHeader(code int)        { b.status = code }
func (b *bufferedResponse) Write(p []byte) (int, error) { return b.body.Write(p) }

// serveBootstrappedIndex embeds initial language, status, and first history
// page into index.html so the UI renders immediately without startup RPC roundtrips.
func (s *ClipboardService) serveBootstrappedIndex(w http.ResponseWriter, r *http.Request, next http.Handler) {
	buf := &bufferedResponse{header: make(http.Header), status: http.StatusOK}
	next.ServeHTTP(buf, r)
	body := buf.body.Bytes()
	if buf.status == http.StatusOK && strings.Contains(buf.header.Get("Content-Type"), "text/html") {
		if injected, ok := s.injectBootstrap(body); ok {
			body = injected
			buf.header.Set("Cache-Control", "no-store")
			buf.header.Set("Content-Length", strconv.Itoa(len(body)))
		}
	}
	for k, vals := range buf.header {
		w.Header()[k] = vals
	}
	w.WriteHeader(buf.status)
	_, _ = w.Write(body)
}

func (s *ClipboardService) injectBootstrap(html []byte) ([]byte, bool) {
	idx := bytes.Index(html, []byte("</head>"))
	if idx < 0 {
		return nil, false
	}
	language, err := s.Language()
	if err != nil {
		return nil, false
	}
	page, err := s.List("", false, 0)
	if err != nil {
		return nil, false
	}
	if page.Entries == nil {
		page.Entries = []history.Entry{}
	}
	// encoding/json escapes '<', '>', '&', U+2028, and U+2029 so the payload
	// is safe inside an inline <script> tag even for arbitrary clipboard previews.
	payload, err := json.Marshal(startupBootstrap{
		Language: language,
		Status:   s.Status(),
		Page:     page,
	})
	if err != nil {
		return nil, false
	}
	script := make([]byte, 0, len(payload)+46)
	script = append(script, `<script>window.__PASTEWIN_BOOTSTRAP__=`...)
	script = append(script, payload...)
	script = append(script, `;</script>`...)
	out := make([]byte, 0, len(html)+len(script))
	out = append(out, html[:idx]...)
	out = append(out, script...)
	out = append(out, html[idx:]...)
	return out, true
}
