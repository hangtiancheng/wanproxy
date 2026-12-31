package monitor

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMonitorStats(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"proxies":[{"name":"entry","peerCodec":{"stats":{"incomingToCodecBytes":42}}}]}`)
	}))
	defer srv.Close()
	s := &Service{url: srv.URL, client: srv.Client()}
	fs, err := s.Status()
	if err != nil {
		t.Fatal(err)
	}
	if stats := StatsOf(fs, "entry", "peerCodec"); stats == nil || stats.IncomingToCodecBytes != 42 {
		t.Fatal(stats)
	}
	for _, slot := range []string{"interfaceCodec", "bad"} {
		if StatsOf(fs, "entry", slot) != nil {
			t.Fatal("missing counter reported as available")
		}
	}
}
