package bench

import (
	"context"
	"github.com/hangtiancheng/wanproxy/server/internal/payload"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoundtripChecksUpload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			io.Copy(io.Discard, r.Body)
			io.WriteString(w, `{"bytes":32,"sha256":"wrong"}`)
			return
		}
		io.Copy(w, payload.NewReader(payload.Mixed, 32, 42))
	}))
	defer srv.Close()
	if r := Run(t.Context(), "http", srv.URL, "", "", "roundtrip", payload.Mixed, 32, 42); r.OK || r.Error == "" {
		t.Fatal(r)
	}
}

func TestCanceledTransfer(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	defer srv.Close()
	if res := Run(ctx, "http", srv.URL, "", "", "download", payload.Random, 1024, 1); res.OK || res.Error == "" {
		t.Fatal(res)
	}
}
