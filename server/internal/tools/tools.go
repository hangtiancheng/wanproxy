package tools

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hangtiancheng/wanproxy/server/internal/files"
	"github.com/hangtiancheng/wanproxy/server/internal/paths"
	"github.com/hangtiancheng/wanproxy/wanproxy/xcodec"
)

type HashCount struct {
	Hash  string `json:"hash"`
	Count int    `json:"count"`
}

type Frame struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail,omitempty"`
}

type FrameSummary struct {
	Extract     int         `json:"extract"`
	Ref         int         `json:"ref"`
	Escape      int         `json:"escape"`
	Data        int         `json:"data"`
	DataBytes   int         `json:"dataBytes"`
	TopHashes   []HashCount `json:"topHashes"`
	FirstFrames []Frame     `json:"firstFrames"`
}

type AnalyzeResult struct {
	File       FileRef      `json:"file"`
	Inband     Inband       `json:"inband"`
	Dictionary Dictionary   `json:"dictionary"`
	Frames     FrameSummary `json:"frames"`
}

type FileRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type Inband struct {
	CompressedSize int64   `json:"compressedSize"`
	Ratio          float64 `json:"ratio"`
	Stats          string  `json:"stats"`
}

type Dictionary struct {
	FirstPassSize  int64   `json:"firstPassSize"`
	SecondPassSize int64   `json:"secondPassSize"`
	Ratio          float64 `json:"ratio"`
}

type Service struct {
	files *files.Service
}

func NewService(f *files.Service) *Service { return &Service{files: f} }

func (s *Service) Analyze(ctx context.Context, fileID string) (*AnalyzeResult, error) {
	meta, err := s.files.Get(fileID)
	if err != nil {
		return nil, err
	}
	src := s.files.FilePath(fileID)
	workDir, err := os.MkdirTemp(paths.ToolsDir, "analyze-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(workDir)

	tack := paths.TackBin

	inbandPath := filepath.Join(workDir, "inband.tack")
	dictPath := filepath.Join(workDir, "dict.cache")
	dict1Path := filepath.Join(workDir, "dict1.tack")
	dict2Path := filepath.Join(workDir, "dict2.tack")

	inbandStats, err := runTack(ctx, tack, []string{"-c", "-s", src}, inbandPath)
	if err != nil {
		return nil, err
	}
	inbandSize, err := fileSize(inbandPath)
	if err != nil {
		return nil, err
	}

	if _, err := runTack(ctx, tack, []string{"-c", "-p", dictPath, src}, dict1Path); err != nil {
		return nil, err
	}
	if _, err := runTack(ctx, tack, []string{"-c", "-p", dictPath, src}, dict2Path); err != nil {
		return nil, err
	}
	dict1Size, err := fileSize(dict1Path)
	if err != nil {
		return nil, err
	}
	dict2Size, err := fileSize(dict2Path)
	if err != nil {
		return nil, err
	}

	in, err := os.Open(inbandPath)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	frames, err := summarizeContext(ctx, in)
	if err != nil {
		return nil, err
	}
	var inbandRatio, dictRatio float64
	if meta.Size > 0 {
		inbandRatio = float64(inbandSize) / float64(meta.Size)
		dictRatio = float64(dict2Size) / float64(meta.Size)
	}
	return &AnalyzeResult{
		File: FileRef{ID: meta.ID, Name: meta.Name, Size: meta.Size},
		Inband: Inband{
			CompressedSize: inbandSize,
			Ratio:          inbandRatio,
			Stats:          inbandStats,
		},
		Dictionary: Dictionary{
			FirstPassSize:  dict1Size,
			SecondPassSize: dict2Size,
			Ratio:          dictRatio,
		},
		Frames: frames,
	}, nil
}

func fileSize(p string) (int64, error) {
	st, err := os.Stat(p)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

func runTack(ctx context.Context, tack string, args []string, outFile string) (string, error) {
	cmd := exec.CommandContext(ctx, tack, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	f, err := os.Create(outFile)
	if err != nil {
		return "", err
	}
	cmd.Stdout = f
	runErr := cmd.Run()
	closeErr := f.Close()
	if runErr != nil {
		return stderr.String(), fmt.Errorf("tack %s failed: %v: %s", strings.Join(args, " "), runErr, stderr.String())
	}
	if closeErr != nil {
		return stderr.String(), closeErr
	}
	return stderr.String(), nil
}

func summarize(in io.Reader) (FrameSummary, error) {
	return summarizeContext(context.Background(), in)
}
func summarizeContext(ctx context.Context, in io.Reader) (FrameSummary, error) {
	summary := FrameSummary{
		TopHashes:   []HashCount{},
		FirstFrames: []Frame{},
	}
	counts := make(map[string]int)
	var order []string
	bump := func(h string) {
		if _, ok := counts[h]; !ok {
			order = append(order, h)
		}
		counts[h]++
	}

	reader := bufio.NewReaderSize(in, 65536)
	raw := false
	for {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		b, err := reader.Peek(1)
		if err == io.EOF {
			break
		}
		if err != nil {
			return summary, err
		}
		var frame Frame
		if b[0] != xcodec.Magic {
			buf, _ := reader.Peek(reader.Buffered())
			n := xcodec.ReadRawPrefix(buf)
			summary.DataBytes += n
			reader.Discard(n)
			if raw {
				continue
			}
			raw = true
			summary.Data++
			frame.Kind = "data"
		} else {
			raw = false
			buf, err := reader.Peek(min(max(reader.Buffered(), 2), xcodec.SegmentLength+2))
			if err != nil {
				return summary, err
			}
			fr, n, status, err := xcodec.ReadFrame(buf)
			if status == xcodec.FrameReadNeedMore {
				buf, _ = reader.Peek(xcodec.SegmentLength + 2)
				fr, n, status, err = xcodec.ReadFrame(buf)
			}
			if err != nil {
				return summary, err
			}
			if status != xcodec.FrameReadOK {
				return summary, io.ErrUnexpectedEOF
			}
			switch fr.Kind {
			case xcodec.FrameEscape:
				summary.Escape++
				frame.Kind = "escape"
			case xcodec.FrameExtract:
				summary.Extract++
				frame.Kind = "hash-declare"
				fr.Hash = xcodec.HashSegment(fr.Segment)
			case xcodec.FrameRef:
				summary.Ref++
				frame.Kind = "hash-reference"
			case xcodec.FrameBackref:
				summary.Ref++
				frame.Kind = "back-reference"
			}
			if fr.Kind == xcodec.FrameExtract || fr.Kind == xcodec.FrameRef {
				h := fmt.Sprintf("%016x", fr.Hash)
				bump(h)
				frame.Detail = h[:12] + "…"
			}
			reader.Discard(n)
		}
		if len(summary.FirstFrames) < 24 {
			summary.FirstFrames = append(summary.FirstFrames, frame)
		}
	}
	list := make([]HashCount, 0, len(order))
	for _, h := range order {
		list = append(list, HashCount{Hash: h, Count: counts[h]})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Count > list[j].Count })
	if len(list) > 8 {
		list = list[:8]
	}
	summary.TopHashes = list
	return summary, nil
}
