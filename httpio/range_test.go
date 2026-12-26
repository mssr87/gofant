// SPDX-License-Identifier: GPL-3.0-or-later

package httpio_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mssr87/gofant/httpio"
)

// Use net/http's range server without binding a socket in the normal suite.
type handlerTransport func(http.ResponseWriter, *http.Request)

func (h handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	recorder := httptest.NewRecorder()
	h(recorder, req)
	response := recorder.Result()
	response.Request = req
	return response, nil
}

func serveObject(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("ETag", `"version-1"`)
	http.ServeContent(w, req, "data", time.Time{}, strings.NewReader("abcdefgh"))
}

func TestRangeReader(t *testing.T) {
	var requests atomic.Int32
	client := &http.Client{Transport: handlerTransport(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Accept-Encoding") != "identity" {
			t.Error("range requests must ask for an identity representation")
		}
		if requests.Add(1) == 1 {
			if req.Header.Get("Range") != "bytes=0-0" || req.Header.Get("If-Match") != "" {
				t.Errorf("unexpected probe headers %v", req.Header)
			}
		} else if req.Header.Get("If-Match") != `"version-1"` {
			t.Errorf("range request has incorrect version header %v", req.Header)
		}
		serveObject(w, req)
	})}
	reader, err := httpio.OpenRange(t.Context(), client, "https://example.invalid/data")
	if err != nil {
		t.Fatal(err)
	}
	if reader.Size() != 8 {
		t.Fatalf("size %d, want 8", reader.Size())
	}
	var group sync.WaitGroup
	for _, tc := range []struct {
		offset int64
		size   int
		want   string
		err    error
	}{
		{1, 3, "bcd", nil},
		{5, 3, "fgh", nil},
		{6, 5, "gh", io.EOF},
		{8, 1, "", io.EOF},
		{10, 0, "", nil},
	} {
		group.Go(func() {
			buf := make([]byte, tc.size)
			n, err := reader.ReadAt(buf, tc.offset)
			if string(buf[:n]) != tc.want || !errors.Is(err, tc.err) {
				t.Errorf("read at %d: got %q, %v; want %q, %v", tc.offset, buf[:n], err, tc.want, tc.err)
			}
		})
	}
	group.Wait()
	if _, err := reader.ReadAt(make([]byte, 1), -1); err == nil {
		t.Error("negative offset was accepted")
	}
	if got := requests.Load(); got != 4 {
		t.Errorf("made %d requests, want 4", got)
	}
}

func TestOpenRangeRejectsInvalidResponses(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		tag      string
		ranges   string
		encoding string
		length   string
		body     string
		wantErr  error
	}{
		{name: "ignores range", status: 200, body: "abcdefgh", wantErr: httpio.ErrRangeUnsupported},
		{name: "weak ETag", status: 206, tag: `W/"v1"`, ranges: "bytes 0-0/8", body: "a"},
		{name: "missing ETag", status: 206, ranges: "bytes 0-0/8", body: "a"},
		{name: "unknown size", status: 206, tag: `"v1"`, ranges: "bytes 0-0/*", body: "a"},
		{name: "wrong offset", status: 206, tag: `"v1"`, ranges: "bytes 1-1/8", body: "b"},
		{name: "compressed", status: 206, tag: `"v1"`, ranges: "bytes 0-0/8", encoding: "gzip", body: "a"},
		{name: "wrong content length", status: 206, tag: `"v1"`, ranges: "bytes 0-0/8", length: "2", body: "a"},
		{name: "short body", status: 206, tag: `"v1"`, ranges: "bytes 0-0/8", wantErr: io.ErrUnexpectedEOF},
		{name: "oversized body", status: 206, tag: `"v1"`, ranges: "bytes 0-0/8", body: "ab"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: handlerTransport(func(w http.ResponseWriter, _ *http.Request) {
				if tc.tag != "" {
					w.Header().Set("ETag", tc.tag)
				}
				w.Header().Set("Content-Range", tc.ranges)
				w.Header().Set("Content-Encoding", tc.encoding)
				if tc.length != "" {
					w.Header().Set("Content-Length", tc.length)
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			})}
			reader, err := httpio.OpenRange(t.Context(), client, "https://example.invalid/data")
			if err == nil || reader != nil || (tc.wantErr != nil && !errors.Is(err, tc.wantErr)) {
				t.Fatalf("reader %v, error %v, want %v", reader, err, tc.wantErr)
			}
		})
	}
}

func TestRangeReaderRejectsChangedObject(t *testing.T) {
	for _, change := range []string{"precondition", "new ETag", "new size", "redirect"} {
		t.Run(change, func(t *testing.T) {
			client := &http.Client{Transport: handlerTransport(func(w http.ResponseWriter, req *http.Request) {
				if req.Header.Get("If-Match") == "" || req.URL.Path == "/elsewhere" {
					serveObject(w, req)
					return
				}
				switch change {
				case "precondition":
					w.WriteHeader(http.StatusPreconditionFailed)
				case "new ETag":
					w.Header().Set("ETag", `"version-2"`)
					w.Header().Set("Content-Range", "bytes 1-1/8")
					w.WriteHeader(http.StatusPartialContent)
					io.WriteString(w, "b")
				case "new size":
					w.Header().Set("ETag", `"version-1"`)
					w.Header().Set("Content-Range", "bytes 1-1/9")
					w.WriteHeader(http.StatusPartialContent)
					io.WriteString(w, "b")
				case "redirect":
					http.Redirect(w, req, "/elsewhere", http.StatusFound)
				}
			})}
			reader, err := httpio.OpenRange(t.Context(), client, "https://example.invalid/data")
			if err != nil {
				t.Fatal(err)
			}
			if n, err := reader.ReadAt(make([]byte, 1), 1); n != 0 || !errors.Is(err, httpio.ErrObjectChanged) {
				t.Fatalf("got (%d, %v), want changed-object error", n, err)
			}
		})
	}
}

func TestRangeReaderPinsProbeRedirectAndHonorsContext(t *testing.T) {
	var redirects int
	client := &http.Client{Transport: handlerTransport(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/latest" {
			redirects++
			http.Redirect(w, req, "/version-1", http.StatusFound)
			return
		}
		serveObject(w, req)
	})}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader, err := httpio.OpenRange(ctx, client, "https://example.invalid/latest")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reader.ReadAt(make([]byte, 1), 2); err != nil || redirects != 1 {
		t.Fatalf("ReadAt error %v after %d redirects", err, redirects)
	}
	cancel()
	if n, err := reader.ReadAt(make([]byte, 1), 2); n != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("got (%d, %v) after cancellation", n, err)
	}
}

func TestRangeReaderEmptyObject(t *testing.T) {
	client := &http.Client{Transport: handlerTransport(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Range", "bytes */0")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
	})}
	reader, err := httpio.OpenRange(t.Context(), client, "https://example.invalid/empty")
	if err != nil || reader.Size() != 0 {
		t.Fatalf("empty reader %v, error %v", reader, err)
	}
	if n, err := reader.ReadAt(make([]byte, 1), 0); n != 0 || err != io.EOF {
		t.Fatalf("read empty reader = (%d, %v)", n, err)
	}
}
