package web

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type bufferWriteCloser struct {
	bytes.Buffer
	closed bool
}

func (b *bufferWriteCloser) Close() error {
	b.closed = true
	return nil
}

func TestVideogenFrameMultipartUploadWritesOrderedFrameStream(t *testing.T) {
	gin.SetMode(gin.TestMode)

	videoDir := t.TempDir()
	renderDir := t.TempDir()
	sessionID := "multipart-session"
	stream := &bufferWriteCloser{}

	sessMu.Lock()
	sessions[sessionID] = &RenderSession{ID: sessionID, Dir: renderDir, Total: 7, FrameWriter: stream}
	sessMu.Unlock()
	t.Cleanup(func() {
		sessMu.Lock()
		delete(sessions, sessionID)
		sessMu.Unlock()
	})

	router := gin.New()
	RegisterVideogenRoutes(router.Group(RoutePrefix), videoDir)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("session_id", sessionID); err != nil {
		t.Fatalf("write session_id: %v", err)
	}
	if err := writer.WriteField("start_idx", "7"); err != nil {
		t.Fatalf("write start_idx: %v", err)
	}

	payloads := [][]byte{[]byte("first-frame"), []byte("second-frame")}
	for _, payload := range payloads {
		part, err := writer.CreateFormFile("frames", "frame.jpg")
		if err != nil {
			t.Fatalf("create frame part: %v", err)
		}
		if _, err := io.Copy(part, bytes.NewReader(payload)); err != nil {
			t.Fatalf("write frame part: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, RoutePrefix+"/videogen/frame", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /videogen/frame status = %d, want %d, body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}

	if got, want := stream.Bytes(), bytes.Join(payloads, nil); !bytes.Equal(got, want) {
		t.Fatalf("written frame stream = %q, want %q", got, want)
	}
	if stream.closed {
		t.Fatal("frame upload should not close the render stream")
	}

	sessMu.Lock()
	total := sessions[sessionID].Total
	sessMu.Unlock()
	if total != 7+len(payloads) {
		t.Fatalf("session total = %d, want %d", total, 7+len(payloads))
	}
}

func TestCleanupOldRenderSessionsClosesAbandonedEncoder(t *testing.T) {
	sessionID := "stale-session"
	renderDir := t.TempDir()
	outPath := filepath.Join(t.TempDir(), "stale.mp4")
	if err := os.WriteFile(outPath, []byte("partial"), 0644); err != nil {
		t.Fatalf("write output fixture: %v", err)
	}
	stream := &bufferWriteCloser{}
	done := make(chan error, 1)
	done <- nil

	sessMu.Lock()
	sessions[sessionID] = &RenderSession{
		ID:          sessionID,
		Dir:         renderDir,
		OutPath:     outPath,
		FrameWriter: stream,
		EncoderDone: done,
		LastActive:  time.Now().Add(-time.Hour),
	}
	sessMu.Unlock()
	t.Cleanup(func() {
		sessMu.Lock()
		delete(sessions, sessionID)
		sessMu.Unlock()
	})

	CleanupOldRenderSessions(time.Minute)

	sessMu.Lock()
	_, ok := sessions[sessionID]
	sessMu.Unlock()
	if ok {
		t.Fatal("stale render session should be removed")
	}
	if !stream.closed {
		t.Fatal("stale render stream should be closed")
	}
	if _, err := os.Stat(renderDir); !os.IsNotExist(err) {
		t.Fatalf("render temp dir should be removed, stat err=%v", err)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("partial output should be removed, stat err=%v", err)
	}
}

func TestMain(m *testing.M) {
	// Reuse the test executable as a portable FFmpeg stand-in that consumes frames until EOF.
	if os.Getenv("MUSIC_DL_TEST_RENDER_ENCODER") == "1" {
		if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestVideogenInitConcurrentSessions(t *testing.T) {
	gin.SetMode(gin.TestMode)

	fakeFFmpeg, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSIC_DL_TEST_RENDER_ENCODER", "1")
	t.Setenv("MUSIC_DL_FFMPEG", fakeFFmpeg)

	videoDir := t.TempDir()
	router := gin.New()
	RegisterVideogenRoutes(router.Group(RoutePrefix), videoDir)

	initRequest := func(source, id string) *http.Request {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if err := writer.WriteField("source", source); err != nil {
			t.Fatalf("write source: %v", err)
		}
		if err := writer.WriteField("id", id); err != nil {
			t.Fatalf("write id: %v", err)
		}
		part, err := writer.CreateFormFile("audio_file", "clip.mp3")
		if err != nil {
			t.Fatalf("create audio_file: %v", err)
		}
		if _, err := part.Write([]byte("fake-audio")); err != nil {
			t.Fatalf("write audio_file: %v", err)
		}
		if err := writer.Close(); err != nil {
			t.Fatalf("close multipart: %v", err)
		}

		req := httptest.NewRequest(http.MethodPost, RoutePrefix+"/videogen/init", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		return req
	}

	prefix := strings.Repeat("a", 32)
	requests := []*http.Request{
		initRequest("../../evil", "../track*1"),
		initRequest("../../evil", "../track*1"),
		initRequest("local", prefix+"01"),
		initRequest("local", prefix+"02"),
	}
	responses := make([]*httptest.ResponseRecorder, len(requests))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, req := range requests {
		wg.Go(func() {
			<-start
			responses[i] = httptest.NewRecorder()
			router.ServeHTTP(responses[i], req)
		})
	}
	close(start)
	wg.Wait()

	token := regexp.MustCompile(`^[A-Z2-7]{26,}$`)
	outputName := regexp.MustCompile(`^render_[A-Z2-7]{26,}\.mp4$`)
	seenIDs := make(map[string]bool)
	seenPaths := make(map[string]bool)
	for _, rec := range responses {
		if rec.Code != http.StatusOK {
			t.Errorf("POST /videogen/init status = %d, body=%s", rec.Code, rec.Body.String())
			continue
		}
		var resp struct {
			SessionID string `json:"session_id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Errorf("decode response: %v", err)
			continue
		}
		sid := resp.SessionID
		if !token.MatchString(sid) || seenIDs[sid] {
			t.Errorf("invalid or repeated session ID %q", sid)
		}
		seenIDs[sid] = true
		sessMu.Lock()
		sess := sessions[sid]
		sessMu.Unlock()
		if sess == nil {
			t.Errorf("session %q missing from sessions map", sid)
			continue
		}
		t.Cleanup(func() {
			sessMu.Lock()
			delete(sessions, sid)
			sessMu.Unlock()
			abortRenderSession(sess)
		})
		if filepath.Dir(sess.OutPath) != videoDir || filepath.Base(sess.OutPath) != sess.OutName || seenPaths[sess.OutPath] {
			t.Errorf("invalid or repeated output path %q", sess.OutPath)
		}
		seenPaths[sess.OutPath] = true
		if !outputName.MatchString(sess.OutName) || strings.Contains(sess.OutName, sid) {
			t.Errorf("expected independent random output name, got %q for %q", sess.OutName, sid)
		}
	}
}

func TestCancelVideoRemovesOnlyActiveRender(t *testing.T) {
	router := gin.New()
	videoDir := t.TempDir()
	RegisterVideogenRoutes(router.Group(RoutePrefix), videoDir)
	output := filepath.Join(videoDir, "partial.mp4")
	if err := os.WriteFile(output, []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	stream := &bufferWriteCloser{}
	sessMu.Lock()
	sessions["cancel-test"] = &RenderSession{ID: "cancel-test", Dir: dir, OutPath: output, FrameWriter: stream}
	sessMu.Unlock()
	for attempt := 0; attempt < 2; attempt++ {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("POST", RoutePrefix+"/videogen/cancel",
			strings.NewReader(`{"session_id":"cancel-test"}`)))
		if rec.Code != 204 {
			t.Fatal(rec.Code)
		}
	}
	if !stream.closed {
		t.Fatal("encoder pipe still open")
	}
	for _, path := range []string{dir, output} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("leftover %s: %v", path, err)
		}
	}
}
