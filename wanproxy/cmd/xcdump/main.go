package main

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hangtiancheng/wanproxy/wanproxy/xcodec"
)

var dumpVerbosity int

func main() {
	args := os.Args[1:]
	var files []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			files = append(files, args[i+1:]...)
			i = len(args)
		case arg == "-?" || arg == "-h" || arg == "--help":
			usage()
		case strings.HasPrefix(arg, "-") && arg != "-":
			for _, c := range arg[1:] {
				if c != 'v' {
					usage()
				}
				dumpVerbosity++
			}
		default:
			files = append(files, arg)
		}
	}

	if len(files) == 0 {
		if err := dump(os.Stdin, os.Stdout); err != nil {
			fail(err)
		}
		return
	}
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "could not open %s: %v\n", file, err)
			os.Exit(1)
		}
		err = dump(f, os.Stdout)
		f.Close()
		if err != nil {
			fail(fmt.Errorf("%s: %w", file, err))
		}
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: xcdump [-v] [file ...]")
	os.Exit(1)
}

func fail(err error) { fmt.Fprintf(os.Stderr, "xcdump: %v\n", err); os.Exit(1) }
func dump(in io.Reader, out io.Writer) (err error) {
	w := bufio.NewWriter(out)
	defer func() { err = errors.Join(err, w.Flush()) }()

	var buf []byte
	reader := bufio.NewReader(in)

	chunk := make([]byte, 65536)
	for {
		n, err := reader.Read(chunk)
		if n > 0 {
			buf = append(buf, chunk[:n]...)
			var frameErr error
			buf, frameErr = dumpFrames(w, buf)
			if frameErr != nil {
				return frameErr
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read failed: %w", err)
		}
	}
	if len(buf) > 0 {
		return xcodec.ErrIncompleteStream
	}
	return nil
}

func dumpFrames(w *bufio.Writer, buf []byte) ([]byte, error) {
	for len(buf) > 0 {
		off := -1
		for i := range buf {
			if buf[i] == xcodec.Magic {
				off = i
				break
			}
		}
		if off < 0 {
			printData(w, buf)
			return nil, nil
		}
		if off > 0 {
			printData(w, buf[:off])
			buf = buf[off:]
		}
		if len(buf) == 1 {
			return buf, nil
		}

		frame, consumed, status, err := xcodec.ReadFrame(buf)
		if status == xcodec.FrameReadNeedMore {
			return buf, nil
		}
		if status == xcodec.FrameReadInvalid {
			return nil, err
		}
		buf = buf[consumed:]

		switch frame.Kind {
		case xcodec.FrameEscape:
			fmt.Fprintln(w, "<escape />")
		case xcodec.FrameExtract:
			hash := xcodec.HashSegment(frame.Segment)
			line := "<hash-declare"
			if dumpVerbosity > 0 {
				line += fmt.Sprintf(" hash=\"0x%016x\"", hash)
				if dumpVerbosity > 1 {
					line += " data=\"" + hex.EncodeToString(frame.Segment) + "\""
				}
			}
			fmt.Fprintln(w, line+"/>")
		case xcodec.FrameRef:
			line := "<hash-reference"
			if dumpVerbosity > 0 {
				line += fmt.Sprintf(" hash=\"0x%016x\"", frame.Hash)
			}
			fmt.Fprintln(w, line+"/>")
		case xcodec.FrameBackref:
			line := "<back-reference"
			if dumpVerbosity > 0 {
				line += fmt.Sprintf(" offset=\"%d\"", frame.Index)
			}
			fmt.Fprintln(w, line+"/>")
		}
	}
	return buf, nil
}

func printData(w *bufio.Writer, data []byte) {
	line := "<data"
	if dumpVerbosity > 1 {
		line += " data=\"" + hex.EncodeToString(data) + "\""
	}
	fmt.Fprintln(w, line+"/>")
}
