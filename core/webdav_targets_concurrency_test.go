package core

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const emptyWebDAVMultiStatus = `<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:"></D:multistatus>`

// webDAVCompletionLog 记录各目标 PUT 的完成顺序，用来验证结果顺序与完成顺序无关。
type webDAVCompletionLog struct {
	mu     sync.Mutex
	events []string
}

func (l *webDAVCompletionLog) add(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, name)
}

func (l *webDAVCompletionLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.events)
}

// trackingWebDAVServer 是并发测试用的假 WebDAV：PUT 按 delay 停留，
// 记录同时在途 PUT 的峰值；status 非 0 时返回该状态码模拟失败。
type trackingWebDAVServer struct {
	server   *httptest.Server
	label    string
	delay    time.Duration
	status   int
	log      *webDAVCompletionLog
	inFlight atomic.Int32
	peak     atomic.Int32
	puts     atomic.Int32
}

func newTrackingWebDAVServer(t *testing.T, label string, delay time.Duration, status int, log *webDAVCompletionLog) *trackingWebDAVServer {
	t.Helper()
	tracked := &trackingWebDAVServer{label: label, delay: delay, status: status, log: log}
	tracked.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case "PROPFIND":
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(emptyWebDAVMultiStatus))
		case http.MethodPut:
			_, _ = io.Copy(io.Discard, r.Body)
			current := tracked.inFlight.Add(1)
			for {
				peak := tracked.peak.Load()
				if current <= peak || tracked.peak.CompareAndSwap(peak, current) {
					break
				}
			}
			time.Sleep(tracked.delay)
			tracked.inFlight.Add(-1)
			tracked.puts.Add(1)
			if tracked.log != nil {
				tracked.log.add(tracked.label)
			}
			if tracked.status != 0 {
				http.Error(w, "boom "+tracked.label, tracked.status)
				return
			}
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(tracked.server.Close)
	return tracked
}

func (s *trackingWebDAVServer) target(name, dir string) WebDAVTarget {
	return WebDAVTarget{
		Name:    name,
		URL:     s.server.URL + "/dav",
		Dir:     dir,
		Enabled: true,
	}
}

// webDAVUploadWorkers 决定并发度：单目标返回 1（走同步路径），多目标封顶 4。
func TestWebDAVUploadWorkers(t *testing.T) {
	cases := []struct{ targets, want int }{
		{0, 0},
		{1, 1},
		{2, 2},
		{3, 3},
		{4, 4},
		{5, 4},
		{8, 4},
		{maxWebDAVTargets, webDAVUploadConcurrencyLimit},
	}
	for _, tc := range cases {
		if got := webDAVUploadWorkers(tc.targets); got != tc.want {
			t.Fatalf("webDAVUploadWorkers(%d) = %d, want %d", tc.targets, got, tc.want)
		}
	}
}

// 四目标全成功：完成顺序与配置顺序相反，Succeeded 仍按配置顺序输出。
func TestUploadSongToWebDAVTargetsPreservesConfiguredOrder(t *testing.T) {
	log := &webDAVCompletionLog{}
	names := []string{"A", "B", "C", "D"}
	delays := map[string]time.Duration{
		"A": 160 * time.Millisecond,
		"B": 120 * time.Millisecond,
		"C": 80 * time.Millisecond,
		"D": 40 * time.Millisecond,
	}
	targets := make([]WebDAVTarget, 0, len(names))
	for _, name := range names {
		tracked := newTrackingWebDAVServer(t, name, delays[name], 0, log)
		targets = append(targets, tracked.target(name, "music"))
	}

	result := UploadSongToWebDAVTargets(WebSettings{WebDAVEnabled: true, WebDAVTargets: targets}, "Song.mp3", []byte("audio"))
	if result.Total != 4 {
		t.Fatalf("Total = %d, want 4", result.Total)
	}
	if !slices.Equal(result.Succeeded, names) {
		t.Fatalf("Succeeded = %v, want configured order %v", result.Succeeded, names)
	}
	if len(result.Failed) != 0 || result.Error() != nil {
		t.Fatalf("all targets should succeed, Failed = %#v err = %v", result.Failed, result.Error())
	}

	completed := log.snapshot()
	if len(completed) != 4 {
		t.Fatalf("completion log = %v, want one event per target", completed)
	}
	if slices.Equal(completed, names) {
		t.Fatalf("test setup is not meaningful: completion order %v equals configured order", completed)
	}
}

// 部分失败：慢的 B 比快的 D 后失败，Failed 仍按配置顺序给出 B、D。
func TestUploadSongToWebDAVTargetsKeepsFailedOrder(t *testing.T) {
	log := &webDAVCompletionLog{}
	targets := []WebDAVTarget{
		newTrackingWebDAVServer(t, "A", 10*time.Millisecond, 0, log).target("A", "music"),
		newTrackingWebDAVServer(t, "B", 160*time.Millisecond, http.StatusInsufficientStorage, log).target("B", "music"),
		newTrackingWebDAVServer(t, "C", 10*time.Millisecond, 0, log).target("C", "music"),
		newTrackingWebDAVServer(t, "D", 40*time.Millisecond, http.StatusInternalServerError, log).target("D", "music"),
	}

	result := UploadSongToWebDAVTargets(WebSettings{WebDAVEnabled: true, WebDAVTargets: targets}, "Song.mp3", []byte("audio"))
	if !slices.Equal(result.Succeeded, []string{"A", "C"}) {
		t.Fatalf("Succeeded = %v, want [A C]", result.Succeeded)
	}
	if len(result.Failed) != 2 {
		t.Fatalf("Failed = %#v, want two entries", result.Failed)
	}
	if result.Failed[0].Name != "B" || result.Failed[1].Name != "D" {
		t.Fatalf("Failed order = [%s %s], want configured order [B D]", result.Failed[0].Name, result.Failed[1].Name)
	}
	if result.Failed[0].Dir != "music" || result.Failed[0].URL != targets[1].URL {
		t.Fatalf("failure metadata = %#v, want target B url and dir", result.Failed[0])
	}

	err := result.Error()
	wantErr := "webdav: 2/4 targets failed: [B] upload to webdav failed: boom B; [D] upload to webdav failed: boom D"
	if err == nil || err.Error() != wantErr {
		t.Fatalf("aggregate error = %v, want %q", err, wantErr)
	}

	completed := log.snapshot()
	if len(completed) != 4 || completed[len(completed)-1] != "B" {
		t.Fatalf("test setup should finish B last, completion log = %v", completed)
	}
	if completed[0] == "A" && completed[1] == "B" && completed[2] == "C" && completed[3] == "D" {
		t.Fatalf("test setup is not meaningful: completion order %v equals configured order", completed)
	}
}

// 8 个目标打到同一台云端，同时在途的 PUT 不能超过并发上限。
func TestUploadSongToWebDAVTargetsCapsConcurrency(t *testing.T) {
	server := newTrackingWebDAVServer(t, "shared", 40*time.Millisecond, 0, nil)
	targets := make([]WebDAVTarget, 0, 8)
	for index := 0; index < 8; index++ {
		targets = append(targets, server.target(fmt.Sprintf("T%d", index), fmt.Sprintf("target-%d", index)))
	}

	result := UploadSongToWebDAVTargets(WebSettings{WebDAVEnabled: true, WebDAVTargets: targets}, "Song.mp3", []byte("audio"))
	if len(result.Succeeded) != 8 || len(result.Failed) != 0 {
		t.Fatalf("Succeeded = %v, Failed = %#v, want all 8 targets ok", result.Succeeded, result.Failed)
	}
	if peak := server.peak.Load(); peak > webDAVUploadConcurrencyLimit {
		t.Fatalf("peak in-flight PUTs = %d, want at most %d", peak, webDAVUploadConcurrencyLimit)
	} else if peak < 2 {
		t.Fatalf("peak in-flight PUTs = %d, want concurrent uploads for 8 targets", peak)
	}
	if puts := server.puts.Load(); puts != 8 {
		t.Fatalf("PUT count = %d, want 8", puts)
	}
}

// 单目标走原来的同步路径：worker 数为 1，PUT 不会与其他目标重叠。
func TestUploadSingleWebDAVTargetStaysSequential(t *testing.T) {
	server := newTrackingWebDAVServer(t, "solo", 20*time.Millisecond, 0, nil)
	settings := WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{server.target("solo", "music")},
	}

	if workers := webDAVUploadWorkers(1); workers != 1 {
		t.Fatalf("single target should use the sequential path, workers = %d", workers)
	}

	result := UploadSongToWebDAVTargets(settings, "Song.mp3", []byte("audio"))
	if result.Total != 1 || !slices.Equal(result.Succeeded, []string{"solo"}) || len(result.Failed) != 0 {
		t.Fatalf("unexpected single-target result: %#v", result)
	}
	if peak := server.peak.Load(); peak != 1 {
		t.Fatalf("single target peak in-flight PUTs = %d, want 1", peak)
	}
	if puts := server.puts.Load(); puts != 1 {
		t.Fatalf("single target PUT count = %d, want 1", puts)
	}
}

// 一个目标很慢且最终失败，其他目标不必等它：成功目标在慢目标结束前就已上传完成。
func TestUploadSongToWebDAVTargetsSlowFailureDoesNotBlockOthers(t *testing.T) {
	log := &webDAVCompletionLog{}
	slow := newTrackingWebDAVServer(t, "slow", 500*time.Millisecond, http.StatusBadGateway, log)
	targets := []WebDAVTarget{
		slow.target("slow", "music"),
		newTrackingWebDAVServer(t, "fast-1", 10*time.Millisecond, 0, log).target("fast-1", "music"),
		newTrackingWebDAVServer(t, "fast-2", 10*time.Millisecond, 0, log).target("fast-2", "music"),
		newTrackingWebDAVServer(t, "fast-3", 10*time.Millisecond, 0, log).target("fast-3", "music"),
	}

	start := time.Now()
	result := UploadSongToWebDAVTargets(WebSettings{WebDAVEnabled: true, WebDAVTargets: targets}, "Song.mp3", []byte("audio"))
	elapsed := time.Since(start)

	if !slices.Equal(result.Succeeded, []string{"fast-1", "fast-2", "fast-3"}) {
		t.Fatalf("Succeeded = %v, want the three fast targets", result.Succeeded)
	}
	if len(result.Failed) != 1 || result.Failed[0].Name != "slow" {
		t.Fatalf("Failed = %#v, want only the slow target", result.Failed)
	}

	completed := log.snapshot()
	if len(completed) != 4 || completed[len(completed)-1] != "slow" {
		t.Fatalf("completion log = %v, want fast targets done before the slow one", completed)
	}
	if elapsed >= 2*500*time.Millisecond {
		t.Fatalf("upload took %v, fast targets should not wait for the slow one", elapsed)
	}
}
