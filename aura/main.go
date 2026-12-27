package main

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

const sa = "/var/run/secrets/kubernetes.io/serviceaccount/"

func clusterClient() *http.Client {
	roots := x509.NewCertPool()
	ca, err := os.ReadFile(sa + "ca.crt")
	if err == nil {
		roots.AppendCertsFromPEM(ca)
	}
	return &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func proxy(client *http.Client, path string, fields ...[]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, err := os.ReadFile(sa + "token")
		if err != nil {
			http.Error(w, "cluster unavailable", 503)
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), "GET", "https://kubernetes.default.svc"+path, nil)
		if err != nil {
			http.Error(w, "invalid cluster path", 500)
			return
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, "cluster unavailable", 502)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if len(fields) > 0 {
			if resp.StatusCode != 200 {
				http.Error(w, "resource unavailable", 502)
				return
			}
			project(w, resp.Body, fields)
			return
		}
		if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("X-Content-Type-Options", "nosniff")
		}
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	}
}

func serve(addr string, h http.Handler) {
	s := http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, WriteTimeout: 30 * time.Second}
	log.Fatal(s.ListenAndServe())
}

func main() {
	env := os.Getenv
	client := clusterClient()
	mux := http.NewServeMux()
	mux.Handle("GET /", staticFiles("/etc/caddy"))
	mux.HandleFunc("GET /services", proxy(client, "/apis/"+env("API_GROUP")+"/"+env("API_VERSION")+"/"+env("API_CRD")))
	for _, name := range []string{"pods", "nodes"} {
		mux.HandleFunc("GET /"+name, proxy(client, "/api/v1/"+name))
	}
	mux.HandleFunc("GET /metrics", proxy(client, "/apis/metrics.k8s.io/v1beta1/nodes"))
	mux.HandleFunc("GET /nut", nutHandler(env("API_NUT_URI")))
	if config := env("API_MAP"); config != "" {
		routes, err := parseRoutes(config)
		if err != nil {
			log.Fatal(err)
		}
		gateway := http.NewServeMux()
		gateway.Handle("/", mux)
		for route, spec := range routes {
			gateway.HandleFunc("GET "+route, proxy(client, spec.Path, spec.Fields...))
		}
		go serve(":3000", gateway)
	}
	serve(":8000", mux)
}
