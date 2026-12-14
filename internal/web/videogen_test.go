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
	"runtime"
	"strings"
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

func TestVideogenInitSanitizesSessionIDAndAvoidsCollisions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell stub for ffmpeg")
	}
	gin.SetMode(gin.TestMode)

	fakeFFmpeg := filepath.Join(t.TempDir(), "ffmpeg")
	if err := os.WriteFile(fakeFFmpeg, []byte("#!/bin/sh\ncat >/dev/null\n"), 0755); err != nil {
		t.Fatalf("write fake ffmpeg: %v", err)
	}
	t.Setenv("MUSIC_DL_FFMPEG", fakeFFmpeg)

	videoDir := t.TempDir()
	router := gin.New()
	RegisterVideogenRoutes(router.Group(RoutePrefix), videoDir)

	postInit := func(source, id string) string {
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
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /videogen/init(%q, %q) status = %d, want %d, body=%s", source, id, rec.Code, http.StatusOK, rec.Body.String())
		}
		var resp struct {
			SessionID string `json:"session_id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if resp.SessionID == "" {
			t.Fatal("empty session_id")
		}
		t.Cleanup(func() {
			sessMu.Lock()
			sess := sessions[resp.SessionID]
			delete(sessions, resp.SessionID)
			sessMu.Unlock()
			if sess != nil {
				abortRenderSession(sess)
			}
		})
		return resp.SessionID
	}

	first := postInit("../../evil", "../track*1")
	second := postInit("../../evil", "../track*1")
	if first == second {
		t.Fatalf("concurrent init calls reused session_id %q", first)
	}
	for _, sid := range []string{first, second} {
		if strings.ContainsAny(sid, "/\\*:") || strings.Contains(sid, "..") {
			t.Fatalf("unsanitized session_id %q", sid)
		}
		sessMu.Lock()
		sess := sessions[sid]
		sessMu.Unlock()
		if sess == nil {
			t.Fatalf("session %q missing from sessions map", sid)
		}
		if filepath.Dir(sess.OutPath) != videoDir {
			t.Fatalf("OutPath %q escaped videoDir %q", sess.OutPath, videoDir)
		}
	}
}
