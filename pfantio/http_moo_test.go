// SPDX-License-Identifier: GPL-3.0-or-later

package pfantio

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mssr87/gofant/atmosphere"
	"github.com/mssr87/gofant/httpio"
)

type rangeTestTransport func(*http.Request) (*http.Response, error)

func (f rangeTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestMOOGridHTTPRangeSource(t *testing.T) {
	data := makeOpacityTestGrid(t)
	const version = `"synthetic-grid"`
	local, err := ReadMOOGrid(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, indexed := range []bool{false, true} {
		name := "direct"
		if indexed {
			name = "indexed"
		}
		t.Run(name, func(t *testing.T) {
			var index bytes.Buffer
			if indexed {
				if err := WriteMOOHeaderIndex(&index, bytes.NewReader(data), int64(len(data)), version); err != nil {
					t.Fatal(err)
				}
			}
			var requests, payload int64
			client := &http.Client{Transport: rangeTestTransport(func(req *http.Request) (*http.Response, error) {
				out := httptest.NewRecorder()
				switch {
				case req.URL.Path == "/grid.moo":
					out.Header().Set("ETag", version)
					http.ServeContent(out, req, "grid.moo", time.Time{}, bytes.NewReader(data))
				case indexed && req.URL.Path == "/grid.moo.index":
					http.ServeContent(out, req, "grid.moo.index", time.Time{}, bytes.NewReader(index.Bytes()))
				default:
					http.NotFound(out, req)
				}
				requests++
				payload += int64(out.Body.Len())
				response := out.Result()
				response.Request = req
				return response, nil
			})}
			source, err := httpio.OpenRange(t.Context(), client, "https://example.invalid/grid.moo")
			if err != nil {
				t.Fatal(err)
			}
			var remote *MOOGrid
			if indexed {
				response, err := client.Get("https://example.invalid/grid.moo.index")
				if err != nil {
					t.Fatal(err)
				}
				defer response.Body.Close()
				remote, err = ReadMOOGridWithIndex(source, source.Size(), source.ETag(), response.Body)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				remote, err = ReadMOOGrid(source, source.Size())
				if err != nil {
					t.Fatal(err)
				}
			}
			target := atmosphere.Parameters{TemperatureK: 4500, LogGravityCGS: 3}
			assertSameMOOInterpolation(t, remote, local, target)
			wantRequests, headerBytes := int64(6), int64(3*mooIndexedHeaderSize)
			if indexed {
				wantRequests, headerBytes = 4, int64(index.Len())
			}
			if wantBytes := 1 + headerBytes + 2*(mooRecordSize-modRecordSize); requests != wantRequests || payload != wantBytes {
				t.Fatalf("read %d bytes in %d requests, want %d bytes in %d requests", payload, requests, wantBytes, wantRequests)
			}
		})
	}
}

func TestPublishedMOOGridHTTPRangeSource(t *testing.T) {
	url, path := os.Getenv("GOFANT_REMOTE_MOO_URL"), os.Getenv("GOFANT_LOCAL_MOO")
	if url == "" || path == "" {
		t.Skip("set GOFANT_REMOTE_MOO_URL and GOFANT_LOCAL_MOO for the remote grid comparison")
	}
	var requests, payload atomic.Int64
	client := &http.Client{
		Timeout: 15 * time.Second,
		Transport: rangeTestTransport(func(req *http.Request) (*http.Response, error) {
			requests.Add(1)
			res, err := http.DefaultTransport.RoundTrip(req)
			if err == nil && res.ContentLength > 0 {
				payload.Add(res.ContentLength)
			}
			return res, err
		}),
	}
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	begin := time.Now()
	local, err := ReadMOOGrid(f, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("local header scan: %s", time.Since(begin))

	begin = time.Now()
	source, err := httpio.OpenRange(ctx, client, url)
	if err != nil {
		t.Fatal(err)
	}
	if source.Size() != info.Size() {
		t.Fatalf("remote size %d, local size %d", source.Size(), info.Size())
	}
	var remote *MOOGrid
	mode := "header scan"
	if indexURL := os.Getenv("GOFANT_REMOTE_MOO_INDEX_URL"); indexURL != "" {
		mode = "hosted header index"
		req, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, indexURL, nil)
		if requestErr != nil {
			t.Fatal(requestErr)
		}
		response, getErr := client.Do(req)
		if getErr != nil {
			t.Fatal(getErr)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("header index GET returned %s", response.Status)
		}
		remote, err = ReadMOOGridWithIndex(source, source.Size(), source.ETag(), response.Body)
	} else if path := os.Getenv("GOFANT_LOCAL_MOO_INDEX"); path != "" {
		mode = "locally supplied header index"
		index, openErr := os.Open(path)
		if openErr != nil {
			t.Fatal(openErr)
		}
		defer index.Close()
		remote, err = ReadMOOGridWithIndex(source, source.Size(), source.ETag(), index)
	} else {
		remote, err = ReadMOOGrid(source, source.Size())
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("remote open and %s: %s, %d remote requests, %d remote body bytes",
		mode, time.Since(begin), requests.Load(), payload.Load())
	for _, tc := range []struct {
		name   string
		target atmosphere.Parameters
	}{
		{"solar", atmosphere.Parameters{TemperatureK: 5777, LogGravityCGS: 4.44}},
		{"off-grid", atmosphere.Parameters{TemperatureK: 5625, LogGravityCGS: 2.75, FeH: -.25}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previousRequests, previousBytes := requests.Load(), payload.Load()
			begin := time.Now()
			assertSameMOOInterpolation(t, remote, local, tc.target)
			t.Logf("matching remote and local interpolation: %s, %d remote requests, %d remote body bytes",
				time.Since(begin), requests.Load()-previousRequests, payload.Load()-previousBytes)
		})
	}
}

func assertSameMOOInterpolation(t *testing.T, remote, local *MOOGrid, target atmosphere.Parameters) {
	t.Helper()
	wantModel, wantOpacity, wantSelection, err := local.Grid().InterpolateWithOpacity(target, atmosphere.Options{}, local.ReadOpacity)
	if err != nil {
		t.Fatal(err)
	}
	gotModel, gotOpacity, gotSelection, err := remote.Grid().InterpolateWithOpacity(target, atmosphere.Options{}, remote.ReadOpacity)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotModel, wantModel) || !reflect.DeepEqual(gotOpacity, wantOpacity) ||
		!reflect.DeepEqual(gotSelection, wantSelection) {
		t.Fatal("HTTP and local readers produced different atmosphere, opacity, or model selection")
	}
}
