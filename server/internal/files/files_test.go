package files

import (
	"github.com/hangtiancheng/wanproxy/server/internal/paths"
	"github.com/hangtiancheng/wanproxy/server/internal/payload"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStorage(t *testing.T) {
	dir := t.TempDir()
	oldFiles, oldMeta, oldTools, oldData := paths.FilesDir, paths.MetaPath, paths.ToolsDir, paths.DataDir
	defer func() {
		paths.FilesDir, paths.MetaPath, paths.ToolsDir, paths.DataDir = oldFiles, oldMeta, oldTools, oldData
	}()
	paths.FilesDir, paths.MetaPath, paths.ToolsDir, paths.DataDir = dir, filepath.Join(dir, "index.json"), dir, dir
	s, err := NewService()
	if err != nil {
		t.Fatal(err)
	}
	meta, err := s.Generate("a", 42, payload.Text, 0)
	if err != nil {
		t.Fatal(err)
	}
	s, err = NewService()
	if err != nil {
		t.Fatal(err)
	}
	if m, err := s.Get(meta.ID); err != nil || m.Seed == nil || *m.Seed != 0 {
		t.Fatal(m, err)
	}
	path := paths.MetaPath
	paths.MetaPath = dir
	if _, err = s.Store("b", strings.NewReader("data")); err == nil {
		t.Fatal("write succeeded with broken metadata path")
	}
	if err = s.Remove(meta.ID); err == nil {
		t.Fatal("remove succeeded with broken metadata path")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 || len(s.List()) != 1 {
		t.Fatal(entries, err)
	}
	paths.MetaPath = path
	if err = s.Remove(meta.ID); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"null", "[", `[{"id":"../x"}]`} {
		if err = os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = NewService(); err == nil {
			t.Fatal(data)
		}
	}
}
