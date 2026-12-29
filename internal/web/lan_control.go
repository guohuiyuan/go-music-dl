package web

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
)

// LanControlInfo describes the runtime state and reachable URLs for LAN remote
// control in desktop and Android embedded-server modes.
type LanControlInfo struct {
	DesktopMode bool     `json:"desktopMode"`
	Platform    string   `json:"platform"`
	Enabled     bool     `json:"enabled"`
	Listening   bool     `json:"listening"`
	Port        string   `json:"port,omitempty"`
	Addresses   []string `json:"addresses,omitempty"`
	RemoteURLs  []string `json:"remoteUrls,omitempty"`
	WebURLs     []string `json:"webUrls,omitempty"`
	LastError   string   `json:"lastError,omitempty"`
}

type desktopRuntimeState struct {
	mu               sync.Mutex
	desktopMode      bool
	port             string
	lanListening     bool
	lastError        string
	rebindCh         chan bool
	probeCh          chan struct{}
	settingsObserver func(core.WebSettings)
}

var desktopRuntime = &desktopRuntimeState{}

// SetDesktopSettingsObserver registers a callback invoked whenever WebSettings
// are saved in desktop mode (e.g. to sync Windows tray and autostart settings).
func SetDesktopSettingsObserver(observer func(core.WebSettings)) {
	desktopRuntime.mu.Lock()
	desktopRuntime.settingsObserver = observer
	desktopRuntime.mu.Unlock()
}

func notifyDesktopSettingsObserver(settings core.WebSettings) {
	desktopRuntime.mu.Lock()
	observer := desktopRuntime.settingsObserver
	desktopRuntime.mu.Unlock()
	if observer != nil {
		observer(settings)
	}
}

// UpdateDesktopSettings mutates, saves, and applies desktop/LAN runtime changes.
func UpdateDesktopSettings(mutator func(*core.WebSettings)) (core.WebSettings, error) {
	settings := core.GetWebSettings()
	previousLAN := settings.LanControlEnabled
	if mutator != nil {
		mutator(&settings)
	}
	if err := core.SaveWebSettings(settings); err != nil {
		return core.GetWebSettings(), err
	}
	saved := core.GetWebSettings()
	notifyDesktopSettingsObserver(saved)
	if saved.LanControlEnabled != previousLAN {
		requestDesktopLANRebind(saved.LanControlEnabled)
	}
	return saved, nil
}

// CurrentLanControlInfo returns the current LAN remote control status and URLs.
func CurrentLanControlInfo() LanControlInfo {
	settings := core.GetWebSettings()
	desktopRuntime.mu.Lock()
	desktopMode := desktopRuntime.desktopMode
	port := desktopRuntime.port
	listening := desktopRuntime.lanListening
	lastErr := desktopRuntime.lastError
	desktopRuntime.mu.Unlock()

	info := LanControlInfo{
		DesktopMode: desktopMode,
		Platform:    runtime.GOOS,
		Enabled:     settings.LanControlEnabled,
		Listening:   listening,
		Port:        port,
		LastError:   lastErr,
	}

	if port != "" {
		addresses := DetectLANIPv4Addresses()
		info.Addresses = addresses
		prefix := NormalizeBasePath(RoutePrefix)
		for _, ip := range addresses {
			base := fmt.Sprintf("http://%s:%s%s", ip, port, prefix)
			info.RemoteURLs = append(info.RemoteURLs, base+"/remote")
			info.WebURLs = append(info.WebURLs, base)
		}
	}
	return info
}

func requestDesktopLANRebind(enableLAN bool) {
	desktopRuntime.mu.Lock()
	ch := desktopRuntime.rebindCh
	desktopRuntime.mu.Unlock()
	if ch == nil {
		return
	}
	// Coalesce rapid toggles so the latest desired state always wins.
	select {
	case ch <- enableLAN:
	default:
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- enableLAN:
		default:
		}
	}
}

// DetectLANIPv4Addresses enumerates reachable non-loopback IPv4 addresses on
// this device. It combines net.Interfaces with a non-transmitting UDP route
// lookup so Android 11+ (where netlink is blocked by SELinux) still resolves
// the active Wi-Fi LAN IP.
func DetectLANIPv4Addresses() []string {
	seen := make(map[string]struct{})
	var candidates []string

	addIP := func(ip net.IP) {
		if ip == nil {
			return
		}
		v4 := ip.To4()
		if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.IsLinkLocalMulticast() || v4.IsUnspecified() || v4.IsMulticast() {
			return
		}
		addr := v4.String()
		if _, exists := seen[addr]; exists {
			return
		}
		seen[addr] = struct{}{}
		candidates = append(candidates, addr)
	}

	if outbound := detectOutboundLANIPv4(); outbound != nil {
		addIP(outbound)
	}

	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				switch v := addr.(type) {
				case *net.IPNet:
					addIP(v.IP)
				case *net.IPAddr:
					addIP(v.IP)
				}
			}
		}
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		pi := lanIPv4Priority(candidates[i])
		pj := lanIPv4Priority(candidates[j])
		if pi != pj {
			return pi < pj
		}
		return candidates[i] < candidates[j]
	})
	return candidates
}

func detectOutboundLANIPv4() net.IP {
	for _, target := range []string{"223.5.5.5:80", "1.1.1.1:80", "8.8.8.8:80"} {
		conn, err := net.DialTimeout("udp4", target, 200*time.Millisecond)
		if err != nil {
			continue
		}
		localAddr, ok := conn.LocalAddr().(*net.UDPAddr)
		_ = conn.Close()
		if ok && localAddr != nil && localAddr.IP != nil {
			if v4 := localAddr.IP.To4(); v4 != nil && !v4.IsLoopback() {
				return v4
			}
		}
	}
	return nil
}

func lanIPv4Priority(addr string) int {
	switch {
	case strings.HasPrefix(addr, "192.168."):
		return 0
	case strings.HasPrefix(addr, "10."):
		return 1
	case isRFC172PrivateIPv4(addr):
		return 2
	default:
		return 3
	}
}

func isRFC172PrivateIPv4(addr string) bool {
	ip := net.ParseIP(addr).To4()
	return ip != nil && ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31
}

// desktopLANGuardMiddleware enforces LAN access controls in desktop/Android
// mode: loopback requests always have full access, while non-loopback LAN
// requests are only permitted when LanControlEnabled is enabled and cannot
// access sensitive host-only configuration or cookie endpoints.
func desktopLANGuardMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if isLoopbackHost(c.Request.RemoteAddr) {
			c.Next()
			return
		}

		if !core.GetWebSettings().LanControlEnabled {
			if wantsHTML(c) {
				c.Data(http.StatusForbidden, "text/html; charset=utf-8", []byte(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>局域网控制未开启</title><style>body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;background:#f8fafc;color:#0f172a;display:grid;place-items:center;min-height:100vh;margin:0;padding:24px;box-sizing:border-box}main{max-width:460px;background:#fff;border:1px solid #e2e8f0;border-radius:16px;padding:24px;box-shadow:0 12px 32px rgba(15,23,42,.08)}h1{margin:0 0 10px;font-size:20px}p{margin:0;line-height:1.6;color:#475569}</style></head><body><main><h1>局域网远程控制未开启</h1><p>请在运行 music-dl 的电脑或 Android 设备上打开「系统设置 → 常规」，开启「允许同局域网设备通过浏览器远程控制」后再访问。</p></main></body></html>`))
			} else {
				c.JSON(http.StatusForbidden, gin.H{
					"error":   "lan_control_disabled",
					"message": "局域网远程控制未开启，请在宿主设备的系统设置中开启",
				})
			}
			c.Abort()
			return
		}

		if isDesktopHostOnlyRoute(c.Request.Method, c.Request.URL.Path) {
			c.JSON(http.StatusForbidden, gin.H{
				"error":   "host_only_endpoint",
				"message": "该设置仅允许在宿主设备本机操作",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

func isDesktopHostOnlyRoute(method, requestPath string) bool {
	prefix := NormalizeBasePath(RoutePrefix)
	rel := strings.TrimPrefix(requestPath, prefix)
	if rel == requestPath {
		return false
	}
	rel = strings.TrimRight(rel, "/")
	switch {
	case rel == "/cookies":
		return true
	case rel == "/settings" && method != http.MethodGet && method != http.MethodHead:
		return true
	case rel == "/open_download_dir":
		return true
	case strings.HasPrefix(rel, "/qrlogin"):
		return true
	default:
		return false
	}
}

func desktopListenAddress(port string, enableLAN bool) string {
	if enableLAN {
		return ":" + port
	}
	return "127.0.0.1:" + port
}

func serveDesktopWithLANControl(handler http.Handler, port string) {
	rebindCh := make(chan bool, 1)
	var probeCh chan struct{}
	if runtime.GOOS == "ios" {
		probeCh = make(chan struct{}, 1)
	}
	desiredLAN := core.GetWebSettings().LanControlEnabled

	desktopRuntime.mu.Lock()
	desktopRuntime.desktopMode = true
	desktopRuntime.port = port
	desktopRuntime.rebindCh = rebindCh
	desktopRuntime.probeCh = probeCh
	desktopRuntime.lastError = ""
	desktopRuntime.mu.Unlock()

	defer func() {
		desktopRuntime.mu.Lock()
		desktopRuntime.desktopMode = false
		desktopRuntime.lanListening = false
		desktopRuntime.rebindCh = nil
		desktopRuntime.probeCh = nil
		desktopRuntime.mu.Unlock()
	}()

	runDesktopListeners(handler, port, desiredLAN, rebindCh, probeCh, net.Listen)
}

// Keep the pre-bound socket on startup. Recovery may only bind that same
// loopback address, never the LAN address or a different port.
func serveEmbeddedLoopback(handler http.Handler, port string, initial net.Listener) {
	probes := make(chan struct{}, 1)
	desktopRuntime.mu.Lock()
	desktopRuntime.probeCh = probes
	desktopRuntime.mu.Unlock()
	defer func() {
		desktopRuntime.mu.Lock()
		desktopRuntime.probeCh = nil
		desktopRuntime.mu.Unlock()
	}()
	runDesktopListeners(handler, port, false, nil, probes, func(_, address string) (net.Listener, error) {
		if initial != nil {
			first := initial
			initial = nil
			return first, nil
		}
		return net.Listen("tcp4", address)
	})
}

// ProbeDesktopListener coalesces iOS activation events without blocking UIKit.
func ProbeDesktopListener() {
	desktopRuntime.mu.Lock()
	ch := desktopRuntime.probeCh
	desktopRuntime.mu.Unlock()
	select {
	case ch <- struct{}{}:
	default:
	}
}

// On iOS a suspended app can keep its WebView but lose the listening socket.
// Replace only the HTTP listener, keeping the DB, queue and routes alive.
func runDesktopListeners(handler http.Handler, port string, desiredLAN bool, rebindCh <-chan bool, probeCh <-chan struct{}, listen func(string, string) (net.Listener, error)) {
	var retry time.Duration
listenLoop:
	for {
		if retry > 0 {
			select {
			case next, ok := <-rebindCh:
				if !ok {
					return
				}
				desiredLAN = next
			case <-probeCh:
			case <-time.After(retry):
			}
			retry = min(2*retry, 3*time.Second)
		}
		listenAddr := desktopListenAddress(port, desiredLAN)
		actualLAN := desiredLAN
		lastErr := ""

		listener, err := listen("tcp", listenAddr)
		if err != nil && desiredLAN {
			lastErr = fmt.Sprintf("监听局域网端口失败，已回退到仅本机访问：%v", err)
			fmt.Fprintf(os.Stderr, "Failed to bind LAN address %s (%v); falling back to 127.0.0.1:%s\n", listenAddr, err, port)
			actualLAN = false
			listenAddr = "127.0.0.1:" + port
			listener, err = listen("tcp", listenAddr)
		}
		if err != nil {
			desktopRuntime.mu.Lock()
			desktopRuntime.lanListening = false
			desktopRuntime.lastError = err.Error()
			desktopRuntime.mu.Unlock()
			if retry > 0 {
				continue
			}
			if strings.Contains(strings.ToLower(err.Error()), "address already in use") {
				fmt.Fprintf(os.Stderr, "Failed to start web server: port %s is already in use.\n", port)
				return
			}
			fmt.Fprintf(os.Stderr, "Failed to start web server on %s: %v\n", listenAddr, err)
			return
		}

		desktopRuntime.mu.Lock()
		desktopRuntime.lanListening = actualLAN
		desktopRuntime.lastError = lastErr
		desktopRuntime.mu.Unlock()

		fmt.Printf("Desktop web listening on %s (lan=%v)\n", listenAddr, actualLAN)

		genCtx, genCancel := context.WithCancel(context.Background())
		srv := &http.Server{
			Handler: handler,
			BaseContext: func(net.Listener) context.Context {
				return genCtx
			},
		}

		serveErrCh := make(chan error, 1)
		go func() {
			serveErrCh <- srv.Serve(listener)
		}()

		started := time.Now()
		for {
			select {
			case nextLAN, ok := <-rebindCh:
				genCancel()
				_ = srv.Close()
				<-serveErrCh
				if !ok {
					return
				}
				desiredLAN = nextLAN
				retry = 0
				continue listenLoop
			case <-probeCh:
				if desktopListenerHealthy(port) {
					continue
				}
				fmt.Fprintln(os.Stderr, "Restoring unresponsive local HTTP listener")
				genCancel()
				_ = srv.Close()
				<-serveErrCh
				retry = 100 * time.Millisecond
				continue listenLoop
			case serveErr := <-serveErrCh:
				genCancel()
				if serveErr == nil || errors.Is(serveErr, http.ErrServerClosed) {
					return
				}
				fmt.Fprintf(os.Stderr, "Desktop web server stopped with error: %v\n", serveErr)
				if probeCh == nil {
					return
				}
				_ = srv.Close()
				if retry == 0 || time.Since(started) > 5*time.Second {
					retry = 100 * time.Millisecond
				}
				continue listenLoop
			}
		}
	}
}

func desktopListenerHealthy(port string) bool {
	// Never reuse a pre-suspension connection or send the probe via a proxy.
	client := http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		Timeout:       800 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	for attempt := 0; attempt < 2; attempt++ {
		resp, err := client.Get("http://127.0.0.1:" + port + RoutePrefix + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			return true
		}
		if attempt == 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	return false
}

// RegisterRemoteControlRoutes mounts the mobile-friendly LAN remote control
// page and its read-only discovery/search endpoints.
func RegisterRemoteControlRoutes(api *gin.RouterGroup) {
	providers := defaultAISearchProviders()

	api.GET("/remote", func(c *gin.Context) {
		c.HTML(http.StatusOK, "remote.html", gin.H{
			"Root":       RoutePrefix,
			"LanControl": CurrentLanControlInfo(),
		})
	})

	api.GET("/api/lan/info", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, CurrentLanControlInfo())
	})

	api.GET("/api/remote/search", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		query := strings.TrimSpace(c.Query("q"))
		if query == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "missing_query", "message": "请输入搜索关键词"})
			return
		}

		limit := 20
		if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
			if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
				if parsed > 50 {
					parsed = 50
				}
				limit = parsed
			}
		}

		var requestedSources []string
		if rawSource := strings.TrimSpace(c.Query("source")); rawSource != "" && !strings.EqualFold(rawSource, "all") {
			for _, part := range strings.Split(rawSource, ",") {
				if trimmed := strings.TrimSpace(part); trimmed != "" {
					requestedSources = append(requestedSources, trimmed)
				}
			}
		}
		sources, err := parseAIPlayerSources(requestedSources)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_sources", "message": err.Error()})
			return
		}

		result := executeAISongSearch(query, sources, "", limit, providers)
		c.JSON(http.StatusOK, gin.H{
			"query":     query,
			"total":     result.Total,
			"truncated": result.Truncated,
			"songs":     result.Songs,
			"errors":    result.Errors,
		})
	})
}
