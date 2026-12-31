package payload

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"io"
	"testing"
)

func TestTextPatternProperties(t *testing.T) {
	const size = 4 << 20
	a, err := SHA256(Text, size, 42)
	if err != nil {
		t.Fatal(err)
	}
	b, err := SHA256(Text, size, 42)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("text pattern is not deterministic")
	}
	c, _ := SHA256(Text, size, 43)
	if a == c {
		t.Fatal("different seeds must differ")
	}

	data := make([]byte, size)
	if n, err := io.ReadFull(NewReader(Text, size, 42), data); err != nil || n != size {
		t.Fatalf("read %d/%d: %v", n, size, err)
	}

	var zbuf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&zbuf, 6)
	zw.Write(data)
	zw.Close()
	t.Logf("zlib ratio: %.3f (%d -> %d)", float64(zbuf.Len())/float64(size), size, zbuf.Len())

	seen := map[[32]byte]int{}
	dup, total := 0, 0
	h := sha256.New()
	for i := 0; i+2048 <= size; i += 256 {
		h.Reset()
		h.Write(data[i : i+2048])
		var sum [32]byte
		copy(sum[:], h.Sum(nil))
		total++
		if seen[sum] > 0 {
			dup++
		}
		seen[sum]++
	}
	t.Logf("duplicate 2048B windows: %d/%d (%.1f%%)", dup, total, 100*float64(dup)/float64(total))
	if zbuf.Len() > size/4 {
		t.Errorf("text should compress below 25%%, got %d", zbuf.Len())
	}
	if dup == 0 {
		t.Errorf("text should contain duplicate segments for dedup")
	}
}

func TestPatternReadBoundaries(t *testing.T) {
	for _, p := range []Pattern{Random, Repeat, Mixed, Text} {
		const size = 20*BlockSize + 13
		want, err := io.ReadAll(NewReader(p, size, 42))
		if err != nil || len(want) != size {
			t.Fatal(p, err)
		}
		r := NewReader(p, size, 42)
		for i := 0; i < size; i += 17 {
			buf := make([]byte, 17)
			n, err := r.Read(buf)
			if err != nil || n != min(17, size-i) || !bytes.Equal(buf[:n], want[i:i+n]) {
				t.Fatalf("%s offset %d: %d %v", p, i, n, err)
			}
		}
	}
}

func TestRandomDoesNotRepeatAfter16MiB(t *testing.T) {
	const period = 16 << 20
	r := NewReader(Random, period+BlockSize, 42)
	var a, b [BlockSize]byte
	if _, err := io.ReadFull(r, a[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(io.Discard, r, period-BlockSize); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(r, b[:]); err != nil || a == b {
		t.Fatal("random stream repeated", err)
	}
}
