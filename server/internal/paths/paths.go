package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
)

var SERVER_ROOT = resolveRoot()

var REPO_ROOT = filepath.Dir(SERVER_ROOT)

var WANPROXY_GO_ROOT = filepath.Join(REPO_ROOT, "wanproxy")

var (
	DataDir           = filepath.Join(SERVER_ROOT, "data")
	FilesDir          = filepath.Join(DataDir, "files")
	ToolsDir          = filepath.Join(DataDir, "tools")
	MetaPath          = filepath.Join(DataDir, "files.json")
	ConfigPath        = filepath.Join(DataDir, "wanproxy.json")
	HostKeyPath       = filepath.Join(DataDir, "ssh-hostkey.pem")
	XCachePath        = filepath.Join(DataDir, "wanproxy.xcache")
	ExampleConfigPath = filepath.Join(SERVER_ROOT, "demo", "wanproxy.example.json")

	WanproxyBin = binPath("wanproxy")
	TackBin     = binPath("tack")
	XcdumpBin   = binPath("xcdump")
)

func binPath(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(WANPROXY_GO_ROOT, "bin", name)
}

func resolveRoot() string {
	if env := os.Getenv("SERVER_ROOT"); env != "" {
		if abs, err := filepath.Abs(env); err == nil {
			return abs
		}
		return env
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		cand := filepath.Dir(filepath.Dir(filepath.Dir(file)))
		if looksLikeRoot(cand) {
			return cand
		}
	}
	if exe, err := os.Executable(); err == nil {
		if cand := walkUp(filepath.Dir(exe)); cand != "" {
			return cand
		}
	}
	if wd, err := os.Getwd(); err == nil {
		if cand := walkUp(wd); cand != "" {
			return cand
		}
	}
	wd, _ := os.Getwd()
	return wd
}

func walkUp(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if looksLikeRoot(d) {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return ""
		}
	}
}

func looksLikeRoot(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "demo", "wanproxy.example.json"))
	return err == nil
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0
		}
		return n
	}
	return def
}

func ServerPort() int { return envInt("PORT", envInt("SERVER_PORT", 3101)) }

func MonitorPort() int { return envInt("MONITOR_PORT", 9901) }

func SSHEchoPort() int { return envInt("SSH_ECHO_PORT", 8349) }

func EnsureDirs() error {
	for _, dir := range []string{DataDir, FilesDir, ToolsDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func ValidatePorts(ports ...int) error {
	used := map[int]bool{8310: true, 8311: true, 8312: true, 8320: true, 8321: true, 8330: true, 8340: true, 8341: true, 8351: true, 8352: true}
	for _, port := range ports {
		if port < 1 || port > 65535 || used[port] {
			return fmt.Errorf("invalid or conflicting port %d", port)
		}
		used[port] = true
	}
	return nil
}
