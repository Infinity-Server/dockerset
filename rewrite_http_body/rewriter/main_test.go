package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

func rewriteHandler(next http.Handler) http.Handler {
	return &RewriteBody{stage: "response", detail: Detail{
		method: "GET", url: regexp.MustCompile(`^/api/v1/user/repos$`),
		search:      regexp.MustCompile(`https://gitea.example`),
		replacement: []byte("http://gitea.internal"),
	}, next: next}
}

func TestPaginationAndConnectionReuse(t *testing.T) {
	var connections int32
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "1" || r.Header.Get("Authorization") != "Bearer test" {
			t.Errorf("lost query or authorization: %s", r.URL)
		}
		if r.URL.Query().Get("filter") != "a+b & c" {
			t.Error("query escaping changed")
		}
		body := fmt.Sprintf(`[{"id":%s,"clone_url":"https://gitea.example/repo.git"}]`, r.URL.Query().Get("page"))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, body)
	}))
	upstream.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			atomic.AddInt32(&connections, 1)
		}
	}
	upstream.Start()
	defer upstream.Close()
	proxy := newPassProxy(upstream.Listener.Addr().String())
	defer proxy.Transport.(*http.Transport).CloseIdleConnections()
	handler := rewriteHandler(proxy)
	for page := 1; page <= 20; page++ {
		req := httptest.NewRequest("GET", fmt.Sprintf("http://gitea.internal/api/v1/user/repos?limit=1&page=%d&filter=a%%2Bb+%%26+c", page), nil)
		req.Header.Set("Authorization", "Bearer test")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		expected := fmt.Sprintf(`[{"id":%d,"clone_url":"http://gitea.internal/repo.git"}]`, page)
		if rec.Code != 200 || rec.Body.String() != expected {
			t.Fatalf("page %d: %d %s", page, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Content-Length") != "" {
			t.Error("stale content length")
		}
	}
	if n := atomic.LoadInt32(&connections); n != 1 {
		t.Errorf("20 sequential requests used %d upstream connections, want 1", n)
	}
}

func TestUpstreamFailureReturnsBadGateway(t *testing.T) {
	// A closed listener guarantees a refused connection without relying on a fixed port.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	proxy := newPassProxy(address)
	defer proxy.Transport.(*http.Transport).CloseIdleConnections()
	rec := httptest.NewRecorder()
	rewriteHandler(proxy).ServeHTTP(rec, httptest.NewRequest("GET", "http://gitea.internal/api/v1/user/repos?token=secret", nil))
	if rec.Code != 502 || strings.TrimSpace(rec.Body.String()) != "Bad Gateway" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestRedirectIsPassedThrough(t *testing.T) {
	var followed int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/destination" {
			atomic.AddInt32(&followed, 1)
		}
		w.Header().Set("Location", "/destination")
		w.WriteHeader(http.StatusFound)
	}))
	defer upstream.Close()
	proxy := newPassProxy(upstream.Listener.Addr().String())
	defer proxy.Transport.(*http.Transport).CloseIdleConnections()
	rec := httptest.NewRecorder()
	rewriteHandler(proxy).ServeHTTP(rec, httptest.NewRequest("GET", "http://gitea.internal/redirect", nil))
	if rec.Code != 302 || rec.Header().Get("Location") != "/destination" || atomic.LoadInt32(&followed) != 0 {
		t.Fatal("proxy followed or lost redirect")
	}
}
