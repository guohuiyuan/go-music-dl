package core

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRangeStreamOrderedAcrossWindows(t *testing.T) {
	data := make([]byte, 5<<20)
	for i := range data {
		data[i] = byte(i % 251)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "song.mp3", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()
	f, ok, err := NewSourceRangeFetch(srv.URL, "qq", "bytes=451-5145728")
	if !ok || err != nil {
		t.Fatalf("probe: handled=%v err=%v", ok, err)
	}
	var out bytes.Buffer
	if err := f.WriteRangeTo(&out); err != nil || !bytes.Equal(out.Bytes(), data[451:5145729]) {
		t.Fatalf("range mismatch: %d bytes, err=%v", out.Len(), err)
	}
}

func TestRangeStreamRejectsWrongOffsetAndLength(t *testing.T) {
	for _, tc := range []struct{ header, data string }{
		{"bytes 0-3/10", "abcd"}, {"bytes 4-7/10", "abc"}, {"bytes 4-7/10", "abcde"}, {"bytes 4-7/11", "abcd"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Range", tc.header)
			w.WriteHeader(http.StatusPartialContent)
			_, _ = io.WriteString(w, tc.data)
		}))
		f := SourceRangeFetch{URL: srv.URL, Start: 4, End: 7, Total: 10}
		var out bytes.Buffer
		err := f.WriteRangeTo(&out)
		srv.Close()
		if err == nil || out.Len() != 0 {
			t.Fatalf("accepted corrupt chunk %+v", tc)
		}
	}
}

func TestRangeStreamBoundedAndCancelable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var requests atomic.Int32
	windowFull := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 16 {
			close(windowFull)
		}
		<-r.Context().Done()
	}))
	defer srv.Close()
	defer cancel()
	f := SourceRangeFetch{URL: srv.URL, Total: 1 << 40, End: 1<<40 - 1}
	done := make(chan error, 1)
	go func() { done <- f.WriteRangeToContext(ctx, io.Discard) }()
	select {
	case <-windowFull:
		cancel()
	case <-time.After(5 * time.Second):
		t.Fatal("window did not fill")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || requests.Load() > 16 {
			t.Fatalf("requests=%d err=%v", requests.Load(), err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not interrupt pending chunks")
	}
}

func TestRangeProbeBoundaries(t *testing.T) {
	for _, header := range []string{"bytes 0-15/0", "bytes 1-16/50", "bytes 0-15/2", "bytes 0-15/*", "bytes 0-3/50", "garbage/100"} {
		if _, ok := parseContentRangeTotal(header); ok {
			t.Errorf("accepted %q", header)
		}
	}
	for _, total := range []int64{0, -1} {
		if _, _, _, ok := resolveRangeHeader("", total); ok {
			t.Errorf("accepted total %d", total)
		}
	}
}
