package client

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"io"
	"net/http"
	"strings"

	"github.com/andybalholm/brotli"
)

// maxBody caps how much we read from a single response (search pages are ~120 KB;
// 16 MB is a generous safety ceiling).
const maxBody = 16 << 20

// decodeBody reads resp.Body and transparently decompresses gzip, deflate, and
// brotli. We advertise all three in Accept-Encoding to look like Chrome, so the
// Go transport will not auto-decode and we must handle it ourselves.
func decodeBody(resp *http.Response) ([]byte, error) {
	var r io.Reader = io.LimitReader(resp.Body, maxBody)
	switch strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding"))) {
	case "gzip":
		gz, err := gzip.NewReader(r)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		r = gz
	case "deflate":
		zr, err := zlib.NewReader(r)
		if err != nil {
			// Some servers send raw deflate without the zlib header.
			return io.ReadAll(io.LimitReader(resp.Body, maxBody))
		}
		defer zr.Close()
		r = zr
	case "br":
		r = brotli.NewReader(r)
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
