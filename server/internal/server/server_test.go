package server

import (
	"github.com/hangtiancheng/wanproxy/server/internal/benchsvc"
	"github.com/hangtiancheng/wanproxy/server/internal/files"
	"github.com/hangtiancheng/wanproxy/server/internal/paths"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestAPI(t *testing.T) {
	dir := t.TempDir()
	oldFiles, oldMeta, oldTools, oldData := paths.FilesDir, paths.MetaPath, paths.ToolsDir, paths.DataDir
	defer func() {
		paths.FilesDir, paths.MetaPath, paths.ToolsDir, paths.DataDir = oldFiles, oldMeta, oldTools, oldData
	}()
	paths.FilesDir, paths.MetaPath, paths.ToolsDir, paths.DataDir = dir, filepath.Join(dir, "index.json"), dir, dir
	fs, err := files.NewService()
	if err != nil {
		t.Fatal(err)
	}
	meta, err := fs.Store("test.txt", strings.NewReader("abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	b := benchsvc.NewService(nil)
	app := New(fs, nil, b, nil, nil)
	path := "/api/files/" + meta.ID + "/content"
	for _, tc := range []struct {
		header string
		code   int
		body   string
	}{
		{"bytes=-2", 206, "ef"}, {"bytes=2-200", 206, "cdef"}, {"bytes=5-", 206, "f"}, {"bytes=9-", 416, ""}, {"bytes=invalid", 416, ""}, {"", 200, "abcdef"},
	} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Range", tc.header)
		req.Header.Set("Origin", "http://localhost:5173")
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		if w.Code != tc.code || tc.body != "" && w.Body.String() != tc.body || w.Header().Get("Access-Control-Allow-Origin") == "" {
			t.Errorf("%s: %d %v %s", tc.header, w.Code, w.Header(), w.Body.String())
		}
	}
	b.Begin()
	defer b.End()
	for _, tc := range []struct {
		path, body, origin string
		code               int
	}{
		{"/api/daemon/restart", "{}", "", 409},
		{"/api/files/generate", `{"szie":1}`, "", 400},
		{"/api/bench/run", `{"scenario":"invalid"}`, "", 404},
		{"/api/files/generate", "{}{}", "", 400},
		{"/api/files/generate", "null", "", 400},
		{"/api/files/generate", strings.Repeat(" ", 1<<17), "", 400},
		{"/api/files/generate", "{}", "https://example.com", 403},
		{"/api/bench/run", `{"scenario":"direct","size":-1}`, "", 400},
	} {
		req := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
}
