package web

import (
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestIOSDesktopListenerRecovery(t *testing.T) {
	// Exercise both a terminal Accept error and a listener that no longer
	// receives connections at the expected address after suspension.
	for _, mode := range []string{"accept error", "stale socket"} {
		t.Run(mode, func(t *testing.T) {
			initial, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			closeInitial := func() {
				t.Helper()
				if err := initial.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
					t.Errorf("close initial listener: %v", err)
				}
			}
			t.Cleanup(closeInitial)
			addr := initial.Addr().String()
			_, port, err := net.SplitHostPort(addr)
			if err != nil {
				t.Fatal(err)
			}
			rebind := make(chan bool)
			probe := make(chan struct{}, 1)
			done := make(chan struct{})
			ready := make(chan struct{}, 4)
			served := make(chan struct{}, 4)
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != RoutePrefix+"/healthz" {
					t.Errorf("unexpected probe %s", r.URL.Path)
				}
				w.WriteHeader(http.StatusOK)
				served <- struct{}{}
			})
			attempts := 0
			listen := func(network, address string) (net.Listener, error) {
				attempts++
				if address != addr {
					t.Errorf("changed listener scope: %s", address)
				}
				if attempts == 1 {
					if mode == "stale socket" {
						closeInitial()
						address = "127.0.0.1:0"
					} else {
						ready <- struct{}{}
						return initial, nil
					}
				}
				if attempts == 2 {
					return nil, errors.New("temporary bind failure")
				}
				l, err := net.Listen(network, address)
				if err == nil {
					ready <- struct{}{}
				}
				return l, err
			}
			go func() {
				defer close(done)
				runDesktopListeners(handler, port, false, rebind, probe, listen)
			}()
			wait := func(ch <-chan struct{}) {
				t.Helper()
				select {
				case <-ch:
				case <-time.After(6 * time.Second):
					t.Fatal("listener did not recover")
				}
			}
			defer func() {
				close(rebind)
				wait(done)
			}()
			wait(ready)
			if mode == "accept error" {
				probe <- struct{}{}
				wait(served)
				closeInitial()
			} else {
				probe <- struct{}{}
			}
			wait(ready)
			if !desktopListenerHealthy(port) {
				t.Fatal("health endpoint unreachable after retry")
			}
			wait(served)
			probe <- struct{}{}
			wait(served)
			select {
			case <-ready:
				t.Fatal("healthy listener was replaced")
			default:
			}
		})
	}
}
