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

func configureRewrite(t *testing.T, stage string) {
	t.Helper()
	oldStage, oldDetail := STAGE, detail
	t.Cleanup(func() { STAGE, detail = oldStage, oldDetail })
	STAGE = stage
	detail = Detail{method: "GET", url: regexp.MustCompile(`^/login$`),
		header: "Location", search: regexp.MustCompile(`^http://gitea.internal/(.*)$`),
		replacement: []byte("https://gitea.example:4433/$1")}
}

func TestResponseRewritePaginationAndConnectionReuse(t *testing.T) {
	configureRewrite(t, "response")
	var connections int32
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("limit") != "1" || r.URL.Query().Get("state") != "a+b & c" {
			t.Errorf("lost query: %s", r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("lost authorization")
		}
		w.Header().Set("Location", "http://gitea.internal/login/oauth/authorize?state=a%2Bb&client_id=test")
		w.Header().Add("Set-Cookie", "one=1; Path=/")
		w.Header().Add("Set-Cookie", "two=2; Path=/")
		w.WriteHeader(http.StatusFound)
		fmt.Fprint(w, r.URL.Query().Get("page"))
	}))
	upstream.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			atomic.AddInt32(&connections, 1)
		}
	}
	upstream.Start()
	defer upstream.Close()
	proxy, err := NewProxy(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Transport.(*http.Transport).CloseIdleConnections()
	for page := 1; page <= 20; page++ {
		req := httptest.NewRequest("GET", fmt.Sprintf("http://drone.example/login?limit=1&page=%d&state=a%%2Bb+%%26+c", page), nil)
		req.Header.Set("Authorization", "Bearer test")
		rec := httptest.NewRecorder()
		proxy.ServeHTTP(rec, req)
		if rec.Code != 302 || rec.Body.String() != fmt.Sprint(page) {
			t.Fatalf("page %d: %d %s", page, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Location"); got != "https://gitea.example:4433/login/oauth/authorize?state=a%2Bb&client_id=test" {
			t.Fatalf("bad redirect %q", got)
		}
		if len(rec.Header().Values("Set-Cookie")) != 2 {
			t.Error("lost multiple cookies")
		}
	}
	if n := atomic.LoadInt32(&connections); n != 1 {
		t.Errorf("20 requests used %d connections, want 1", n)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "http://drone.example/other?limit=1&state=a%2Bb+%26+c", nil)
	req.Header.Set("Authorization", "Bearer test")
	proxy.ServeHTTP(rec, req)
	if got := rec.Header().Get("Location"); !strings.HasPrefix(got, "http://gitea.internal/") {
		t.Errorf("rewrote unmatched path: %s", got)
	}
}

func TestRequestHeaderRewrite(t *testing.T) {
	configureRewrite(t, "request")
	detail.header = "X-Upstream"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.Header.Values("X-Upstream")
		if len(values) != 2 || values[0] != "https://gitea.example:4433/one" || values[1] != "https://gitea.example:4433/two" {
			t.Errorf("incorrect request headers: %v", values)
		}
		w.Header().Set("Location", "http://gitea.internal/unchanged")
		io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	proxy, err := NewProxy(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Transport.(*http.Transport).CloseIdleConnections()
	req := httptest.NewRequest("GET", "http://drone.example/login", nil)
	req.Header.Add("X-Upstream", "http://gitea.internal/one")
	req.Header.Add("X-Upstream", "http://gitea.internal/two")
	rec := httptest.NewRecorder()
	proxy.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Header().Get("Location") != "http://gitea.internal/unchanged" {
		t.Fatal("request stage modified response")
	}
}

func TestUpstreamFailureReturnsBadGateway(t *testing.T) {
	configureRewrite(t, "response")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	proxy, err := NewProxy("http://" + address)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Transport.(*http.Transport).CloseIdleConnections()
	rec := httptest.NewRecorder()
	proxy.ServeHTTP(rec, httptest.NewRequest("GET", "http://drone.example/login?code=secret", nil))
	if rec.Code != 502 || strings.TrimSpace(rec.Body.String()) != "Bad Gateway" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}
