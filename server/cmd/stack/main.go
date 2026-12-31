package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hangtiancheng/wanproxy/server/internal/paths"
)

const (
	defaultServerPort  = 3101
	defaultClientPort  = 5173
	defaultMonitorPort = 9901
	defaultSSHPort     = 8349
)

type options struct {
	serverPort  int
	clientPort  int
	monitorPort int
	sshEchoPort int
}

func main() {
	args := os.Args[1:]
	command := "help"
	if len(args) > 0 {
		command = args[0]
		args = args[1:]
	}
	opts, err := parseOptions(args)
	if err != nil {
		fail(err)
	}
	root, err := repoRoot()
	if err != nil {
		fail(err)
	}
	if err := dispatch(command, root, opts); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "[stack] %v\n", err)
	os.Exit(1)
}

func logf(format string, args ...any) {
	fmt.Fprintf(os.Stdout, "[stack] "+format+"\n", args...)
}

func parseOptions(args []string) (options, error) {
	opts := options{
		serverPort:  envInt("SERVER_PORT", defaultServerPort),
		clientPort:  envInt("CLIENT_PORT", defaultClientPort),
		monitorPort: envInt("MONITOR_PORT", defaultMonitorPort),
		sshEchoPort: envInt("SSH_ECHO_PORT", defaultSSHPort),
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			return opts, fmt.Errorf("unknown argument %q", arg)
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if !hasValue {
			if i+1 >= len(args) {
				return opts, fmt.Errorf("missing value for --%s", name)
			}
			i++
			value = args[i]
		}
		n, err := strconv.Atoi(value)
		if err != nil {
			return opts, fmt.Errorf("invalid value for --%s: %q", name, value)
		}
		switch name {
		case "server-port":
			opts.serverPort = n
		case "client-port":
			opts.clientPort = n
		case "monitor-port":
			opts.monitorPort = n
		case "ssh-echo-port":
			opts.sshEchoPort = n
		default:
			return opts, fmt.Errorf("unknown option --%s", name)
		}
	}
	return opts, paths.ValidatePorts(opts.serverPort, opts.clientPort, opts.monitorPort, opts.sshEchoPort)

}

func envInt(name string, def int) int {
	if v := os.Getenv(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
		return 0
	}
	return def
}

func repoRoot() (string, error) {
	var candidates []string
	if _, file, _, ok := runtime.Caller(0); ok {
		candidates = append(candidates, filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(file)))))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, wd)
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(filepath.Join(candidate, "go.work")); err == nil {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("cannot locate repository root")
}

func dispatch(command, root string, opts options) error {
	switch command {
	case "help", "--help", "-h":
		help(opts)
		return nil
	case "dev":
		return dev(root, opts)
	case "server":
		return server(root, opts)
	case "client":
		return client(root, opts)
	case "start":
		return start(root, opts)
	case "stop":
		return stop(root)
	case "restart":
		if err := stop(root); err != nil {
			return err
		}
		return start(root, opts)
	case "status":
		return status(root)
	case "logs":
		return logs(root)
	case "open":
		return openBrowser(opts)
	case "install":
		return install(root, opts)
	case "build":
		if err := buildGo(root); err != nil {
			return err
		}
		return buildClient(root, opts)
	case "build-go":
		return buildGo(root)
	case "build-client":
		return buildClient(root, opts)
	case "test":
		if err := testGo(root); err != nil {
			return err
		}
		return testClient(root, opts)
	case "test-go":
		return testGo(root)
	case "test-client":
		return testClient(root, opts)
	case "format-check":
		cmd := exec.Command("gofmt", "-l", "server", "wanproxy")
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil || len(out) > 0 {
			return fmt.Errorf("gofmt check failed: %s", out)
		}
		return run(root, nil, "pnpm", "--dir", "client", "run", "format:check")
	case "clean":
		return clean(root)
	default:
		help(opts)
		return fmt.Errorf("unknown command %q", command)
	}
}

func help(opts options) {
	fmt.Print(`WANProxy demo stack (Go backend + client dashboard)

  dev       backend + client in the foreground (Ctrl-C stops both)
  server    backend only, foreground
  client    client front-end only, foreground
  start     backend + client backgrounded (logs and pidfiles in server/data/)
  stop      stop the background processes
  restart   stop + start
  status    show background process state
  logs      follow the background logs
  open      open the client front-end in a browser
  install   install client dependencies and build the Go backend
  build     build the Go backend and client
  build-go / build-client    build one side
  test      run Go vet/tests and client lint/unit tests/build
  test-go / test-client      check one side
  format-check               check Go and client formatting
  clean     remove build artifacts (runtime data is kept)

`)
	fmt.Printf("  ports: server=%d client=%d monitor=%d sshEcho=%d\n",
		opts.serverPort, opts.clientPort, opts.monitorPort, opts.sshEchoPort)
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func serverBinary(root string) string {
	return filepath.Join(root, "server", "bin", "wanproxy-server"+exeSuffix())
}

func backendEnv(opts options) []string {
	return []string{
		"MONITOR_PORT=" + strconv.Itoa(opts.monitorPort),
		"PORT=" + strconv.Itoa(opts.serverPort),
		"SERVER_PORT=" + strconv.Itoa(opts.serverPort),
		"SSH_ECHO_PORT=" + strconv.Itoa(opts.sshEchoPort),
	}
}

func command(name string, args ...string) *exec.Cmd {
	if runtime.GOOS == "windows" && (name == "pnpm" || name == "npm" || name == "npx") {
		return exec.Command("cmd", append([]string{"/c", name}, args...)...)
	}
	// pnpm may install a POSIX launcher without a shebang. Let the shell
	// handle that case and pass arguments unchanged as positional parameters.
	if name == "pnpm" {
		return exec.Command("sh", append([]string{"-c", `exec pnpm "$@"`, "pnpm"}, args...)...)
	}
	return exec.Command(name, args...)
}

func run(dir string, env []string, name string, args ...string) error {
	cmd := command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func buildGo(root string) error {
	wanproxyDir := filepath.Join(root, "wanproxy")
	binDir := filepath.Join(wanproxyDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	for _, name := range []string{"wanproxy", "xcdump", "tack", "fwdproxy", "diskdup"} {
		target := filepath.Join("bin", name+exeSuffix())
		if err := run(wanproxyDir, nil, "go", "build", "-o", target, "./cmd/"+name); err != nil {
			return err
		}
	}

	serverDir := filepath.Join(root, "server")
	if err := os.MkdirAll(filepath.Join(serverDir, "bin"), 0o755); err != nil {
		return err
	}
	if err := run(serverDir, nil, "go", "build", "-o", filepath.Join("bin", "wanbench"+exeSuffix()), "./cmd/wanbench"); err != nil {
		return err
	}
	return run(serverDir, nil, "go", "build", "-o", filepath.Join("bin", "wanproxy-server"+exeSuffix()), "./cmd/server")
}

func buildClient(root string, opts options) error {
	return run(root, backendEnv(opts), "pnpm", "--dir", "client", "run", "build")
}

func install(root string, opts options) error {
	if err := run(root, nil, "pnpm", "install", "--frozen-lockfile"); err != nil {
		return err
	}
	return buildGo(root)
}

func server(root string, opts options) error {
	if err := buildGo(root); err != nil {
		return err
	}
	return run(root, backendEnv(opts), serverBinary(root))
}

func client(root string, opts options) error {
	return run(root, backendEnv(opts), "pnpm", "--dir", "client", "run", "dev", "--port", strconv.Itoa(opts.clientPort))
}

// Run Vite directly so stopping the stack also stops the listener when
// a package manager creates a separate process group for its scripts.
func vite(root string, opts options) *exec.Cmd {
	cmd := command("node", filepath.Join("node_modules", "vite", "bin", "vite.js"), "--port", strconv.Itoa(opts.clientPort))
	cmd.Dir = filepath.Join(root, "client")
	return cmd
}

func dev(root string, opts options) error {
	if err := buildGo(root); err != nil {
		return err
	}
	logf("backend -> http://127.0.0.1:%d", opts.serverPort)
	logf("client -> http://localhost:%d", opts.clientPort)

	backend := command(serverBinary(root))
	backend.Dir = root
	backend.Env = append(os.Environ(), backendEnv(opts)...)
	backend.Stdin = os.Stdin
	backend.Stdout = os.Stdout
	backend.Stderr = os.Stderr

	clientProc := vite(root, opts)

	clientProc.Env = append(os.Environ(), backendEnv(opts)...)
	isolate(clientProc)
	isolate(backend)
	clientProc.Stdin = os.Stdin
	clientProc.Stdout = os.Stdout
	clientProc.Stderr = os.Stderr

	if err := backend.Start(); err != nil {
		return fmt.Errorf("start backend: %w", err)
	}
	if err := clientProc.Start(); err != nil {
		stopBackend(backend.Process.Pid)
		_ = backend.Wait()
		return fmt.Errorf("start client: %w", err)
	}

	done := make(chan error, 2)
	go func() { done <- backend.Wait() }()
	go func() { done <- clientProc.Wait() }()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)

	select {
	case <-sig:
		stopBackend(backend.Process.Pid)
		killTree(clientProc.Process.Pid)
		<-done
		<-done
		return nil
	case err := <-done:
		stopBackend(backend.Process.Pid)
		killTree(clientProc.Process.Pid)
		<-done
		return err
	}
}

func start(root string, opts options) error {
	if err := buildGo(root); err != nil {
		return err
	}
	pidDir := filepath.Join(root, "server", "data", "pids")
	if err := os.MkdirAll(pidDir, 0o755); err != nil {
		return err
	}

	env := backendEnv(opts)
	backend := command(serverBinary(root))
	backend.Dir = root
	serverPID, err := startOne(pidDir, "server", env, backend, fmt.Sprintf("http://127.0.0.1:%d/", opts.serverPort))
	if err != nil {
		return err
	}
	if _, err := startOne(pidDir, "client", env, vite(root, opts), fmt.Sprintf("http://localhost:%d/", opts.clientPort)); err != nil {
		if serverPID > 1 {
			stopBackend(serverPID)
			_ = os.Remove(filepath.Join(pidDir, "server.pid"))
		}
		return err
	}
	logf("backend -> http://127.0.0.1:%d  log: server/data/server.log", opts.serverPort)
	logf("client -> http://localhost:%d  log: server/data/client.log", opts.clientPort)
	return nil
}

func startOne(pidDir, name string, env []string, cmd *exec.Cmd, url string) (int, error) {
	pidFile := filepath.Join(pidDir, name+".pid")
	if pid, ok := readPid(pidFile); ok && processAlive(pid) {
		logf("%s already running (pid %d)", name, pid)
		return 0, nil
	}
	logPath := filepath.Join(filepath.Dir(pidDir), name+".log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return 0, err
	}
	defer logFile.Close()
	isolate(cmd)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.Env = append(os.Environ(), env...)
	client := http.Client{Timeout: 500 * time.Millisecond}
	ready := func() bool {
		resp, err := client.Get(url)
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}
	if ready() {
		return 0, fmt.Errorf("%s already responds at %s", name, url)
	}
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("start %s: %w", name, err)
	}
	pid := cmd.Process.Pid
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			return 0, fmt.Errorf("%s exited before startup (%v), see %s", name, err, logPath)
		case <-time.After(100 * time.Millisecond):
		}
		if ready() {
			if err := os.WriteFile(pidFile, []byte(strconv.Itoa(pid)), 0600); err != nil {
				killTree(pid)
				return 0, err
			}
			logf("%s started (pid %d)", name, pid)
			return pid, nil
		}
	}
	killTree(pid)
	return 0, fmt.Errorf("%s did not become ready, see %s", name, logPath)
}

func stop(root string) error {
	pidDir := filepath.Join(root, "server", "data", "pids")
	for _, name := range []string{"server", "client"} {
		pidFile := filepath.Join(pidDir, name+".pid")
		pid, ok := readPid(pidFile)
		if ok {
			if name == "server" {
				stopBackend(pid)
			} else {
				killTree(pid)
			}
			logf("stopped %s (pid %d)", name, pid)
		}
		if err := os.Remove(pidFile); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func status(root string) error {
	pidDir := filepath.Join(root, "server", "data", "pids")
	for _, name := range []string{"server", "client"} {
		pid, ok := readPid(filepath.Join(pidDir, name+".pid"))
		switch {
		case !ok:
			logf("%s: not running", name)
		case processAlive(pid):
			logf("%s: running (pid %d)", name, pid)
		default:
			logf("%s: stale pidfile (pid %d)", name, pid)
		}
	}
	return nil
}

func logs(root string) error {
	paths := []string{
		filepath.Join(root, "server", "data", "server.log"),
		filepath.Join(root, "server", "data", "client.log"),
	}
	offsets := make(map[string]int64)
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		start := info.Size() - 4096
		if start < 0 {
			start = 0
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		if _, err := file.Seek(start, io.SeekStart); err != nil {
			file.Close()
			return err
		}
		fmt.Printf("==> %s <==\n", path)
		if _, err := io.Copy(os.Stdout, file); err != nil {
			file.Close()
			return err
		}
		file.Close()
		offsets[path] = info.Size()
	}
	if len(offsets) == 0 {
		logf("no logs yet")
		return nil
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)

	for {
		select {
		case <-sig:
			return nil
		case <-ticker.C:
			for path, offset := range offsets {
				info, err := os.Stat(path)
				if err != nil {
					continue
				}
				if info.Size() < offset {
					offsets[path] = 0
					offset = 0
				}
				if info.Size() == offset {
					continue
				}
				file, err := os.Open(path)
				if err != nil {
					continue
				}
				if _, err := file.Seek(offset, io.SeekStart); err != nil {
					file.Close()
					continue
				}
				n, err := io.Copy(os.Stdout, file)
				file.Close()
				if err != nil {
					return err
				}
				offsets[path] = offset + n
			}
		}
	}
}

func openBrowser(opts options) error {
	url := fmt.Sprintf("http://localhost:%d", opts.clientPort)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("open %s: %w", url, err)
	}
	return nil
}

func testGo(root string) error {
	if err := run(root, nil, "go", "vet", "./server/...", "./wanproxy/..."); err != nil {
		return err
	}
	return run(root, nil, "go", "test", "./server/...", "./wanproxy/...")
}
func testClient(root string, opts options) error {
	return run(root, backendEnv(opts), "pnpm", "--dir", "client", "run", "test")
}

func clean(root string) error {
	for _, path := range []string{
		filepath.Join(root, "wanproxy", "bin"),
		filepath.Join(root, "server", "bin"),
		filepath.Join(root, "client", "dist"),
	} {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	logf("cleaned build artifacts (runtime data kept)")
	return nil
}

func readPid(path string) (int, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 1 || pid > 1<<31-1 {
		return 0, false
	}
	return pid, true
}
