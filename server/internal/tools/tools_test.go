package tools

import (
	"bytes"
	"github.com/hangtiancheng/wanproxy/wanproxy/xcodec"
	"testing"
)

func TestFrames(t *testing.T) {
	data := make([]byte, 65535)
	data = xcodec.AppendFrame(data, xcodec.ExtractFrame(make([]byte, xcodec.SegmentLength)))
	data = xcodec.AppendFrame(data, xcodec.EscapeFrame)
	data = xcodec.AppendFrame(data, xcodec.BackrefFrame(0))
	s, err := summarize(bytes.NewReader(data))
	if err != nil || s.DataBytes != 65535 || s.Data != 1 || s.Escape != 1 || s.Extract != 1 || s.Ref != 1 || len(s.TopHashes) != 1 {
		t.Fatal(s, err)
	}
	if _, err := summarize(bytes.NewReader(data[:len(data)-1])); err == nil {
		t.Fatal("missing truncation error")
	}
}
