// SPDX-License-Identifier: GPL-3.0-or-later

// Package httpio provides HTTP data sources for Go readers.
package httpio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

var (
	// ErrRangeUnsupported indicates that an endpoint served a full response
	// to a byte-range request.
	ErrRangeUnsupported = errors.New("HTTP endpoint did not honor the byte range")
	// ErrObjectChanged indicates that the remote object could no longer be
	// read with the version and size established when opening it.
	ErrObjectChanged = errors.New("HTTP range source changed")
)

// RangeReader reads one HTTP object by byte offset. It makes one request per
// nonempty ReadAt that intersects the object and is safe for concurrent use.
type RangeReader struct {
	ctx    context.Context
	client *http.Client
	url    string
	etag   string
	size   int64
}

var _ io.ReaderAt = (*RangeReader)(nil)

// OpenRange probes an HTTP URL with a one-byte GET. A nonempty object must
// support ranges and provide a strong ETag. Reads are pinned to the resolved
// URL, ETag and size. The supplied context governs the probe and all future
// requests. A nil client uses http.DefaultClient. The reader holds no open
// response body between calls.
func OpenRange(ctx context.Context, client *http.Client, url string) (*RangeReader, error) {
	if client == nil {
		client = http.DefaultClient
	}
	r := &RangeReader{ctx: ctx, client: client, url: url}
	response, err := r.request(0, 0)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusRequestedRangeNotSatisfiable &&
		response.Header.Get("Content-Range") == "bytes */0" {
		return r, nil
	}
	if err := validateStatus(response, false); err != nil {
		return nil, err
	}
	size, err := validateRange(response, 0, 0)
	if err != nil {
		return nil, err
	}
	tags := response.Header.Values("ETag")
	if len(tags) != 1 || !strongETag(tags[0]) {
		return nil, fmt.Errorf("HTTP range source requires a strong ETag")
	}
	if _, err := readRangeBody(response, make([]byte, 1)); err != nil {
		return nil, err
	}
	if response.Request != nil {
		r.url = response.Request.URL.String()
	}
	r.etag, r.size = tags[0], size
	return r, nil
}

// Size returns the object's size in bytes at the time it was opened.
func (r *RangeReader) Size() int64 { return r.size }

// ETag returns the strong object validator from the probe. An empty object
// may have no validator.
func (r *RangeReader) ETag() string { return r.etag }

// ReadAt implements io.ReaderAt. A read extending beyond the end returns
// the available bytes and io.EOF.
func (r *RangeReader) ReadAt(p []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, fmt.Errorf("negative HTTP read offset %d", offset)
	}
	if len(p) == 0 {
		return 0, nil
	}
	if offset >= r.size {
		return 0, io.EOF
	}
	count := min(int64(len(p)), r.size-offset)
	end := offset + count - 1
	response, err := r.request(offset, end)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()

	if response.Request != nil && response.Request.URL.String() != r.url {
		return 0, fmt.Errorf("%w: resolved URL changed", ErrObjectChanged)
	}
	if err := validateStatus(response, true); err != nil {
		return 0, err
	}
	tags := response.Header.Values("ETag")
	if len(tags) != 1 || tags[0] != r.etag {
		return 0, fmt.Errorf("%w: response ETag differs or is missing", ErrObjectChanged)
	}
	size, err := validateRange(response, offset, end)
	if err != nil {
		return 0, err
	}
	if size != r.size {
		return 0, fmt.Errorf("%w: size changed from %d to %d bytes", ErrObjectChanged, r.size, size)
	}

	n, err := readRangeBody(response, p[:count])
	if err == nil && n < len(p) {
		err = io.EOF
	}
	return n, err
}

func (r *RangeReader) request(start, end int64) (*http.Response, error) {
	request, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, err
	}
	if request.URL.Scheme != "http" && request.URL.Scheme != "https" {
		return nil, fmt.Errorf("HTTP range source requires an HTTP or HTTPS URL")
	}
	request.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	request.Header.Set("Accept-Encoding", "identity")
	if r.etag != "" {
		request.Header.Set("If-Match", r.etag)
	}
	return r.client.Do(request)
}

func validateStatus(response *http.Response, opened bool) error {
	switch response.StatusCode {
	case http.StatusPartialContent:
		return nil
	case http.StatusOK:
		return ErrRangeUnsupported
	case http.StatusPreconditionFailed, http.StatusRequestedRangeNotSatisfiable:
		if opened {
			return fmt.Errorf("%w: HTTP status %d", ErrObjectChanged, response.StatusCode)
		}
	}
	return fmt.Errorf("HTTP range request returned status %d", response.StatusCode)
}

// validateRange checks the wire coordinates before any response bytes are used.
func validateRange(response *http.Response, start, end int64) (int64, error) {
	encoding := response.Header.Get("Content-Encoding")
	if response.Uncompressed || (encoding != "" && !strings.EqualFold(encoding, "identity")) {
		return 0, fmt.Errorf("HTTP range response has a non-identity content encoding")
	}
	ranges := response.Header.Values("Content-Range")
	if len(ranges) != 1 {
		return 0, fmt.Errorf("expected one Content-Range in HTTP partial response")
	}
	unit, rest, _ := strings.Cut(ranges[0], " ")
	positions, total, _ := strings.Cut(rest, "/")
	first, last, _ := strings.Cut(positions, "-")
	lo, loErr := parseOffset(first)
	hi, hiErr := parseOffset(last)
	size, sizeErr := parseOffset(total)
	if !strings.EqualFold(unit, "bytes") || loErr != nil || hiErr != nil || sizeErr != nil ||
		lo != start || hi != end || size <= end {
		return 0, fmt.Errorf("invalid Content-Range %q for bytes %d-%d", ranges[0], start, end)
	}
	if length := response.ContentLength; length >= 0 && length != end-start+1 {
		return 0, fmt.Errorf("HTTP range length %d, want %d", length, end-start+1)
	}
	return size, nil
}

func parseOffset(value string) (int64, error) {
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return 0, fmt.Errorf("invalid byte offset")
		}
	}
	return strconv.ParseInt(value, 10, 64)
}

func readRangeBody(response *http.Response, p []byte) (int, error) {
	n, err := io.ReadFull(response.Body, p)
	if err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return n, err
	}
	if response.ContentLength < 0 {
		var extra [1]byte
		switch _, err := io.ReadFull(response.Body, extra[:]); err {
		case io.EOF:
		case nil:
			return 0, fmt.Errorf("HTTP range body exceeds its declared range")
		default:
			return 0, err
		}
	}
	return n, nil
}

func strongETag(tag string) bool {
	if len(tag) < 2 || tag[0] != '"' || tag[len(tag)-1] != '"' {
		return false
	}
	for i := 1; i < len(tag)-1; i++ {
		if b := tag[i]; b < '!' || b == '"' || b == 0x7f {
			return false
		}
	}
	return true
}
