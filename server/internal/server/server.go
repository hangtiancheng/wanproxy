package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	yukino "github.com/hangtiancheng/yukino.go/libs/yukino_http"

	"github.com/hangtiancheng/wanproxy/server/internal/benchsvc"
	"github.com/hangtiancheng/wanproxy/server/internal/files"
	"github.com/hangtiancheng/wanproxy/server/internal/monitor"
	"github.com/hangtiancheng/wanproxy/server/internal/payload"
	"github.com/hangtiancheng/wanproxy/server/internal/tools"
)

const maxTransferSize = 4 * 1024 * 1024 * 1024

type DaemonController interface {
	Restart(clearCache bool) error
}

type Server struct {
	files   *files.Service
	monitor *monitor.Service
	bench   *benchsvc.Service
	tools   *tools.Service
	daemon  DaemonController
}

func New(f *files.Service, m *monitor.Service, b *benchsvc.Service, t *tools.Service, d DaemonController) *yukino.Application {
	s := &Server{files: f, monitor: m, bench: b, tools: t, daemon: d}
	app := yukino.New()
	app.Use(httpLog, cors, yukino.Recovery())

	app.Get("/", s.root)

	api := app.Router("/api")
	api.Get("/files", s.listFiles)
	api.Post("/files/generate", s.generate)
	api.Post("/files/upload", s.upload)
	api.Get("/files/:id/content", s.content)
	api.Delete("/files/:id", s.removeFile)

	api.Get("/monitor/status", s.monitorStatus)
	api.Get("/monitor/scenarios", s.scenarios)

	api.Get("/bench/scenarios", s.scenarios)
	api.Post("/bench/run", s.benchRun)
	api.Post("/bench/experiment", s.experiment)
	api.Post("/bench/sink", s.sink)
	api.Get("/bench/source", s.source)

	api.Post("/daemon/restart", s.restartDaemon)

	api.Post("/tools/analyze", s.analyze)
	return app
}

func httpLog(ctx *yukino.Context, next func()) {
	start := time.Now()
	next()
	log.Printf("[http] %d %s %s in %s", ctx.Status, ctx.Method, ctx.Request.RequestURI,
		time.Since(start).Round(time.Microsecond))
}

func cors(ctx *yukino.Context, next func()) {
	ctx.Set("Vary", "Origin")
	ctx.Set("X-Content-Type-Options", "nosniff")
	if origin := ctx.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Scheme != "http" || u.User != nil || (u.Hostname() != "localhost" && !net.ParseIP(u.Hostname()).IsLoopback()) || origin != "http://"+u.Host {
			errJSON(ctx, http.StatusForbidden, "local origins only")
			return
		}
		ctx.Set("Access-Control-Allow-Origin", origin)
		ctx.Set("Access-Control-Allow-Methods", "GET,POST,DELETE,OPTIONS")
		ctx.Set("Access-Control-Allow-Headers", "Content-Type,Range")
		ctx.Set("Access-Control-Expose-Headers", "Content-Range,Content-Length,Accept-Ranges")
	}
	if ctx.Method == http.MethodOptions {
		ctx.SetStatus(http.StatusNoContent)
		return
	}
	next()
}

func bind(ctx *yukino.Context, out any) error {
	data, err := io.ReadAll(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 64<<10))
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return io.EOF
	}
	if !strings.HasPrefix(strings.TrimSpace(string(data)), "{") {
		return errors.New("expected object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("unexpected trailing input")
	}
	return nil
}

func transferError(ctx *yukino.Context, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		errJSON(ctx, http.StatusRequestEntityTooLarge, "transfer exceeds 4 GiB")
		return
	}
	errJSON(ctx, http.StatusInternalServerError, err.Error())
}

func errJSON(ctx *yukino.Context, status int, msg string) {
	ctx.SetStatus(status)
	ctx.JSON(yukino.H{"error": msg})
}

func (s *Server) root(ctx *yukino.Context, next func()) {
	ctx.JSON(yukino.H{"service": "wanproxy-server", "status": "ok"})
}

func (s *Server) listFiles(ctx *yukino.Context, next func()) {
	ctx.JSON(s.files.List())
}

func (s *Server) generate(ctx *yukino.Context, next func()) {
	var body struct {
		Name    *string `json:"name"`
		Size    *int64  `json:"size"`
		Pattern *string `json:"pattern"`
		Seed    *int64  `json:"seed"`
	}
	if err := bind(ctx, &body); err != nil && !errors.Is(err, io.EOF) {
		errJSON(ctx, http.StatusBadRequest, "invalid JSON")
		return
	}
	patternStr := "mixed"
	if body.Pattern != nil {
		patternStr = *body.Pattern
	}
	pattern, err := payload.ParsePattern(patternStr)
	if err != nil {
		errJSON(ctx, http.StatusBadRequest, err.Error())
		return
	}
	size := int64(16 * 1024 * 1024)
	if body.Size != nil {
		size = *body.Size
	}
	if size < 1 || size > maxTransferSize {
		errJSON(ctx, http.StatusBadRequest, "invalid size")
		return
	}
	seed := int64(42)
	if body.Seed != nil {
		seed = *body.Seed
	}
	name := fmt.Sprintf("test-%s.bin", patternStr)
	if body.Name != nil {
		name = *body.Name
	}
	meta, err := s.files.Generate(name, size, pattern, seed)
	if err != nil {
		errJSON(ctx, http.StatusInternalServerError, err.Error())
		return
	}
	ctx.SetStatus(http.StatusCreated)
	ctx.JSON(meta)
}

func (s *Server) upload(ctx *yukino.Context, next func()) {
	name := ctx.Query("name")
	if name == "" {
		name = "upload.bin"
	}
	meta, err := s.files.Store(name, http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxTransferSize))
	if err != nil {
		transferError(ctx, err)
		return
	}
	ctx.SetStatus(http.StatusCreated)
	ctx.JSON(meta)
}

func (s *Server) removeFile(ctx *yukino.Context, next func()) {
	id := ctx.Param("id")
	if err := s.files.Remove(id); err != nil {
		if errors.Is(err, files.ErrNotFound) {
			errJSON(ctx, http.StatusNotFound, err.Error())
			return
		}
		errJSON(ctx, http.StatusInternalServerError, err.Error())
		return
	}
	ctx.SetStatus(http.StatusNoContent)
}

func (s *Server) content(ctx *yukino.Context, next func()) {
	id := ctx.Param("id")
	meta, err := s.files.Get(id)
	if err != nil {
		errJSON(ctx, http.StatusNotFound, err.Error())
		return
	}
	f, err := os.Open(s.files.FilePath(id))
	if err != nil {
		errJSON(ctx, http.StatusNotFound, "file unavailable")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		errJSON(ctx, http.StatusInternalServerError, err.Error())
		return
	}
	ctx.Set("Content-Type", s.files.ContentType(meta.Name))
	ctx.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": meta.Name}))
	ctx.TakeOver()
	http.ServeContent(ctx.Writer, ctx.Request, meta.Name, st.ModTime(), f)
}

func (s *Server) monitorStatus(ctx *yukino.Context, next func()) {
	raw, err := s.monitor.StatusRaw()
	if err != nil {
		errJSON(ctx, http.StatusBadGateway, err.Error())
		return
	}
	ctx.Set("Content-Type", "application/json")
	ctx.SetStatus(http.StatusOK)
	ctx.Data(raw)
}

func (s *Server) scenarios(ctx *yukino.Context, next func()) {
	ctx.JSON(monitor.Scenarios())
}

func (s *Server) benchRun(ctx *yukino.Context, next func()) {
	var req benchsvc.Request
	if err := bind(ctx, &req); err != nil {
		errJSON(ctx, http.StatusBadRequest, "invalid JSON")
		return
	}
	result, err := s.bench.Run(ctx.Request.Context(), req)
	if err != nil {
		if errors.As(err, new(*benchsvc.ErrUnknownScenario)) {
			errJSON(ctx, http.StatusNotFound, err.Error())
			return
		}
		if errors.Is(err, benchsvc.ErrAlreadyRunning) {
			errJSON(ctx, http.StatusConflict, err.Error())
			return
		}
		errJSON(ctx, http.StatusBadRequest, err.Error())
		return
	}
	ctx.JSON(result)
}

func (s *Server) experiment(ctx *yukino.Context, next func()) {
	var req benchsvc.ExperimentRequest
	if err := bind(ctx, &req); err != nil {
		errJSON(ctx, http.StatusBadRequest, "invalid JSON")
		return
	}
	report, err := s.bench.RunExperiment(ctx.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, benchsvc.ErrAlreadyRunning):
			errJSON(ctx, http.StatusConflict, err.Error())
		case errors.As(err, new(*benchsvc.ErrUnknownScenario)):
			errJSON(ctx, http.StatusNotFound, err.Error())
		default:
			errJSON(ctx, http.StatusBadRequest, err.Error())
		}
		return
	}
	ctx.JSON(report)
}

func (s *Server) restartDaemon(ctx *yukino.Context, next func()) {
	var body struct {
		ClearCache *bool `json:"clearCache"`
	}
	if err := bind(ctx, &body); err != nil && !errors.Is(err, io.EOF) {
		errJSON(ctx, http.StatusBadRequest, "invalid JSON")
		return
	}
	if !s.bench.Begin() {
		errJSON(ctx, http.StatusConflict, "a benchmark or experiment is running")
		return
	}
	defer s.bench.End()
	clearCache := body.ClearCache != nil && *body.ClearCache
	if s.daemon == nil {
		errJSON(ctx, http.StatusNotImplemented, "daemon control is not available")
		return
	}
	if err := s.daemon.Restart(clearCache); err != nil {
		errJSON(ctx, http.StatusInternalServerError, err.Error())
		return
	}
	ctx.JSON(yukino.H{"ok": true, "clearedCache": clearCache})
}

func (s *Server) sink(ctx *yukino.Context, next func()) {
	h := sha256.New()
	n, err := io.Copy(h, http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxTransferSize))
	if err != nil {
		transferError(ctx, err)
		return
	}
	ctx.JSON(yukino.H{"bytes": n, "sha256": hex.EncodeToString(h.Sum(nil))})
}

func (s *Server) source(ctx *yukino.Context, next func()) {
	sizeStr := ctx.Query("size")
	size, err := strconv.ParseInt(sizeStr, 10, 64)
	if err != nil || size < 0 || size > maxTransferSize {
		errJSON(ctx, http.StatusBadRequest, "invalid size")
		return
	}
	patternStr := ctx.Query("pattern")
	if patternStr == "" {
		patternStr = "mixed"
	}
	pattern, err := payload.ParsePattern(patternStr)
	if err != nil {
		errJSON(ctx, http.StatusBadRequest, err.Error())
		return
	}
	seed := int64(42)
	if seedStr := ctx.Query("seed"); seedStr != "" {
		if v, e := strconv.ParseInt(seedStr, 10, 64); e == nil {
			seed = v
		} else {
			errJSON(ctx, http.StatusBadRequest, "invalid seed")
			return
		}
	}
	ctx.Set("Content-Type", "application/octet-stream")
	ctx.Set("Content-Length", strconv.FormatInt(size, 10))
	ctx.TakeOver()
	ctx.SetStatus(http.StatusOK)
	ctx.Writer.WriteHeader(http.StatusOK)
	_, _ = io.Copy(ctx.Writer, payload.NewReader(pattern, size, seed))
}

func (s *Server) analyze(ctx *yukino.Context, next func()) {
	var body struct {
		FileID string `json:"fileId"`
	}
	if err := bind(ctx, &body); err != nil {
		errJSON(ctx, http.StatusBadRequest, "invalid JSON")
		return
	}
	result, err := s.tools.Analyze(ctx.Request.Context(), body.FileID)
	if err != nil {
		if errors.Is(err, files.ErrNotFound) {
			errJSON(ctx, http.StatusNotFound, err.Error())
			return
		}
		errJSON(ctx, http.StatusInternalServerError, err.Error())
		return
	}
	ctx.JSON(result)
}
