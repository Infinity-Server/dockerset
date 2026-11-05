package main

import (
	"bytes"
	"io/ioutil"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"regexp"
	"time"
)

var (
	URL         = os.Getenv("URL")
	STAGE       = os.Getenv("STAGE")
	METHOD      = os.Getenv("METHOD")
	SEARCH      = os.Getenv("SEARCH")
	REPLACEMENT = os.Getenv("REPLACEMENT")

	FORWARD_SERVER = os.Getenv("FORWARD_SERVER")

	LISTEN_PORT = os.Getenv("LISTEN_PORT")
)

type Detail struct {
	url         *regexp.Regexp
	stage       string
	method      string
	search      *regexp.Regexp
	replacement []byte
}

type RewriteBody struct {
	stage        string
	detail       Detail
	lastModified bool
	next         http.Handler
}

func (r *RewriteBody) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
	if r.stage == "response" {
		r.ServeHTTPResponse(rw, req)
	} else {
		r.ServeHTTPRequest(rw, req)
	}
}

func (r *RewriteBody) ServeHTTPResponse(rw http.ResponseWriter, req *http.Request) {
	wrappedWriter := &ResponseWriter{
		lastModified:   r.lastModified,
		ResponseWriter: rw,
	}

	r.next.ServeHTTP(wrappedWriter, req)
	bodyBytes := wrappedWriter.buffer.Bytes()
	contentEncoding := wrappedWriter.Header().Get("Content-Encoding")
	if contentEncoding != "" && contentEncoding != "identity" {
		if _, err := rw.Write(bodyBytes); err != nil {
			log.Printf("unable to write body: %v", err)
		}
		return
	}

	rwt := r.detail
	if rwt.method != "" && rwt.url != nil {
		if rwt.method == req.Method && rwt.url.MatchString(req.URL.Path) {
			bodyBytes = rwt.search.ReplaceAll(bodyBytes, rwt.replacement)
		}
	} else {
		bodyBytes = rwt.search.ReplaceAll(bodyBytes, rwt.replacement)
	}

	if _, err := rw.Write(bodyBytes); err != nil {
		log.Printf("unable to write rewrited body: %v", err)
	}
}

func (r *RewriteBody) ServeHTTPRequest(rw http.ResponseWriter, req *http.Request) {
	bodyBytes, bodyErr := ioutil.ReadAll(req.Body)
	if bodyErr != nil {
		r.next.ServeHTTP(rw, req)
		return
	}
	req.Body = ioutil.NopCloser(bytes.NewBuffer(bodyBytes))

	rwt := r.detail
	if rwt.method != "" && rwt.url != nil {
		if rwt.method == req.Method && rwt.url.MatchString(req.URL.Path) {
			bodyBytes = rwt.search.ReplaceAll(bodyBytes, rwt.replacement)
		}
	} else {
		bodyBytes = rwt.search.ReplaceAll(bodyBytes, rwt.replacement)
	}

	req.Body = ioutil.NopCloser(bytes.NewBuffer(bodyBytes))
	req.ContentLength = int64(len(bodyBytes))
	r.next.ServeHTTP(rw, req)
}

type ResponseWriter struct {
	buffer       bytes.Buffer
	lastModified bool
	wroteHeader  bool
	http.ResponseWriter
}

func (r *ResponseWriter) WriteHeader(statusCode int) {
	if !r.lastModified {
		r.ResponseWriter.Header().Del("Last-Modified")
	}
	r.wroteHeader = true
	r.ResponseWriter.Header().Del("Content-Length")
	r.ResponseWriter.WriteHeader(statusCode)
}

func (r *ResponseWriter) Write(p []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}

	return r.buffer.Write(p)
}

func (r *ResponseWriter) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// newPassProxy shares a bounded connection pool across all requests.
func newPassProxy(forwardServer string) *httputil.ReverseProxy {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// FORWARD_SERVER is the configured upstream, not an environment HTTP proxy.
	transport.Proxy = nil
	transport.DialContext = (&net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext
	transport.MaxIdleConns = 100
	transport.MaxIdleConnsPerHost = 10
	transport.IdleConnTimeout = 90 * time.Second
	transport.ResponseHeaderTimeout = 30 * time.Second

	return &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			// Preserve Path, RawPath and RawQuery, including pagination parameters.
			req.URL.Scheme = "http"
			req.URL.Host = forwardServer
		},
		Transport: transport,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			// Avoid logging URLs, which can contain access tokens in query strings.
			log.Printf("upstream request failed: %T", err)
			http.Error(w, "Bad Gateway", http.StatusBadGateway)
		},
	}
}

func main() {
	handler := &RewriteBody{}
	handler.stage = STAGE
	handler.detail.method = METHOD
	handler.detail.replacement = []byte(REPLACEMENT)

	url, err := regexp.Compile(URL)
	if err != nil {
		log.Println(err.Error())
		return
	}
	handler.detail.url = url

	search, err := regexp.Compile(SEARCH)
	if err != nil {
		log.Println(err.Error())
		return
	}
	handler.detail.search = search

	handler.next = newPassProxy(FORWARD_SERVER)

	http.HandleFunc("/", handler.ServeHTTP)
	errInfo := http.ListenAndServe(":"+LISTEN_PORT, nil)
	if err != nil {
		log.Println(errInfo.Error())
		return
	}
	log.Printf("[CHECKER] start http server on port %s ...\n", LISTEN_PORT)
}
