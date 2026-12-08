package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pastewin/internal/clipimage"
)

func TestImageAssetsBoundToHistoryIDs(t *testing.T) {
	s := testService(t)
	img, err := clipimage.Normalize(image.NewNRGBA(image.Rect(0, 0, 300, 100)))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.store.AddContent("", img); err != nil {
		t.Fatal(err)
	}
	page, _ := s.store.List("", false, 0)
	id := page.Entries[0].ID
	handler := s.imageAssets(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(418) }))
	for _, size := range []string{"thumbnail", "image"} {
		r := httptest.NewRecorder()
		handler.ServeHTTP(r, httptest.NewRequest("GET", fmt.Sprintf("/history-image/%d/%s.png", id, size), nil))
		want := img.PNG
		if size == "thumbnail" {
			want = img.Thumbnail
		}
		if r.Code != 200 || r.Header().Get("Content-Type") != "image/png" || r.Header().Get("Cache-Control") != "no-store" || !bytes.Equal(r.Body.Bytes(), want) {
			t.Fatalf("bad image response: %d", r.Code)
		}
	}
	for _, path := range []string{"/history-image/../history.db", "/history-image/0/image.png", "/history-image/9999/image.png", "/history-image/1/../../history.db", "/history-image/1/arbitrary.png"} {
		r := httptest.NewRecorder()
		handler.ServeHTTP(r, httptest.NewRequest("GET", path, nil))
		if r.Code != 404 {
			t.Fatalf("accepted path %s", path)
		}
	}
	s.store.Delete(id)
	r := httptest.NewRecorder()
	handler.ServeHTTP(r, httptest.NewRequest("GET", fmt.Sprintf("/history-image/%d/image.png", id), nil))
	if r.Code != 404 {
		t.Fatal("deleted image still served")
	}
}

func TestBootstrappedIndexInjectsInitialStateAndEscapesHTML(t *testing.T) {
	s := testService(t)
	if err := s.SetLanguage("en"); err != nil {
		t.Fatal(err)
	}
	payloadText := `hello </script><script>alert("xss")</script>`
	if err := s.store.Add(payloadText); err != nil {
		t.Fatal(err)
	}
	const doc = `<!doctype html><html><head><title>PasteWin</title></head><body><div id="root"></div></body></html>`
	handler := s.imageAssets(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(doc))
	}))
	r := httptest.NewRecorder()
	handler.ServeHTTP(r, httptest.NewRequest("GET", "/", nil))
	if r.Code != 200 || r.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected response: code=%d cache=%q", r.Code, r.Header().Get("Cache-Control"))
	}
	body := r.Body.String()
	const prefix = `<script>window.__PASTEWIN_BOOTSTRAP__=`
	start := strings.Index(body, prefix)
	if start < 0 {
		t.Fatalf("missing bootstrap script: %s", body)
	}
	rest := body[start+len(prefix):]
	end := strings.Index(rest, `;</script>`)
	if end < 0 {
		t.Fatalf("unterminated bootstrap script: %s", body)
	}
	rawJSON := rest[:end]
	if strings.Contains(rawJSON, "</script") {
		t.Fatalf("unescaped script terminator in bootstrap JSON: %s", rawJSON)
	}
	var got startupBootstrap
	if err := json.Unmarshal([]byte(rawJSON), &got); err != nil {
		t.Fatalf("invalid bootstrap JSON: %v", err)
	}
	if got.Language != "en" || got.Page.All != 1 || len(got.Page.Entries) != 1 || got.Page.Entries[0].Preview != payloadText {
		t.Fatalf("unexpected bootstrap state: %+v", got)
	}
}
