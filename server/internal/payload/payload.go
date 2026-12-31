package payload

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand/v2"
)

type Pattern string

const (
	Random Pattern = "random"
	Repeat Pattern = "repeat"
	Mixed  Pattern = "mixed"
	Text   Pattern = "text"
)

const BlockSize = 4096

func ParsePattern(s string) (Pattern, error) {
	switch s {
	case string(Random):
		return Random, nil
	case string(Repeat):
		return Repeat, nil
	case string(Mixed):
		return Mixed, nil
	case string(Text):
		return Text, nil
	}
	return "", fmt.Errorf("unknown pattern %q (want random|repeat|mixed|text)", s)
}

var textVocabulary = []string{
	`level=INFO msg="request completed" method=GET path=/api/v1/users status=200 bytes=1843`,
	`level=INFO msg="cache hit" store=redis key=session.ttl hit=true latency_us=142`,
	`level=INFO msg="db query executed" table=orders rows=37 latency_ms=3 plan=index_scan`,
	`level=WARN msg="retrying upstream call" upstream=payments attempt=2 backoff_ms=250`,
	`level=INFO msg="request completed" method=POST path=/api/v1/orders status=201 bytes=921`,
	`level=INFO msg="health check ok" component=api uptime_s=86413 goroutines=214`,
	`level=INFO msg="static asset served" path=/assets/app.css status=304 etag=W/"9f2a"`,
	`level=ERROR msg="connection reset by peer" remote=10.4.2.18:52413 read_bytes=40960`,
	`level=INFO msg="background job finished" queue=emails job=send_digest duration_ms=812`,
	`level=INFO msg="rate limiter state" client_id=web-frontend remaining=412 window_s=60`,
	`level=DEBUG msg="tls handshake complete" version=TLS1.3 cipher=TLS_AES_128_GCM_SHA256`,
	`level=INFO msg="metrics flushed" series=1204 endpoint=prometheus:9090 duration_ms=44`,
}

var textHandlers = []string{
	"ListUsers", "GetOrder", "CreateOrder", "SearchItems", "UpdateCart",
	"Checkout", "RefreshSession", "UploadAsset",
}

func seededStream(seed int64) *rand.ChaCha8 {
	var key [32]byte
	binary.LittleEndian.PutUint64(key[:], uint64(seed))
	return rand.NewChaCha8(key)
}

type Reader struct {
	pattern Pattern
	size    int64
	off     int64
	g       *rand.ChaCha8

	blockA, blockB, blockC []byte
	fresh                  []byte

	textLine []byte
	textPos  int
	textSeq  int64
}

func NewReader(pattern Pattern, size int64, seed int64) *Reader {
	r := &Reader{pattern: pattern, size: size, g: seededStream(seed)}
	switch pattern {
	case Repeat:
		r.blockA = make([]byte, BlockSize)
		r.g.Read(r.blockA)
	case Mixed:
		r.blockA = make([]byte, BlockSize)
		r.blockB = make([]byte, BlockSize)
		r.blockC = make([]byte, BlockSize)
		r.g.Read(r.blockA)
		r.g.Read(r.blockB)
		r.g.Read(r.blockC)
		r.fresh = make([]byte, BlockSize)
	}
	return r
}

func (r *Reader) Read(p []byte) (int, error) {
	if r.off >= r.size {
		return 0, io.EOF
	}
	p = p[:min(int64(len(p)), r.size-r.off)]
	n := 0
	for n < len(p) && r.off < r.size {
		switch r.pattern {
		default:
			return n, fmt.Errorf("invalid pattern %q", r.pattern)
		case Random:
			n, err := r.g.Read(p)
			r.off += int64(n)
			return n, err
		case Repeat:
			pos := int(r.off % BlockSize)
			c := copy(p[n:], r.blockA[pos:])
			n += c
			r.off += int64(c)
		case Mixed:
			chunk := r.off / BlockSize
			pos := int(r.off % BlockSize)
			var src []byte
			if m := chunk % 10; m == 3 || m == 7 || m == 9 {
				if pos == 0 {
					r.g.Read(r.fresh)
				}
				src = r.fresh
			} else {
				switch chunk % 3 {
				case 0:
					src = r.blockA
				case 1:
					src = r.blockB
				default:
					src = r.blockC
				}
			}
			c := copy(p[n:], src[pos:])
			n += c
			r.off += int64(c)
		case Text:
			for n < len(p) && r.off < r.size {
				if r.textPos == len(r.textLine) {
					r.fillTextLine()
				}
				c := copy(p[n:], r.textLine[r.textPos:])
				r.textPos += c
				n += c
				r.off += int64(c)
			}
		}
	}
	return n, nil
}

func (r *Reader) fillTextLine() {
	seq := r.textSeq
	r.textSeq++
	r.textPos = 0

	slot := int(seq % 40)
	if slot >= 30 {
		var fields [9]byte
		r.g.Read(fields[:])
		latency := int(fields[4])*4 + int(fields[5])
		r.textLine = fmt.Appendf(r.textLine[:0],
			`2026-01-15T10:%02d:%02d.%03dZ seq=%d level=INFO msg="request handled" handler=%s duration_ms=%d trace=%x client=10.%d.%d.%d`+"\n",
			(seq/60)%60, seq%60, seq%1000, seq,
			textHandlers[slot%len(textHandlers)], latency, fields[:4],
			fields[6], fields[7], fields[8])
		return
	}
	line := textVocabulary[slot%len(textVocabulary)]
	r.textLine = append(r.textLine[:0], line...)
	r.textLine = append(r.textLine, '\n')
}

func SHA256(pattern Pattern, size int64, seed int64) (string, error) {
	return SHA256Context(context.Background(), pattern, size, seed)
}
func SHA256Context(ctx context.Context, pattern Pattern, size, seed int64) (string, error) {
	h := sha256.New()
	reader := NewReader(pattern, size, seed)
	buf := make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := reader.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
