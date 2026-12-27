package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var invalid = errors.New("invalid NUT configuration or reply")
var safeName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

func readUPS(uri string) (map[string]string, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "nut" || u.Hostname() == "" {
		return nil, invalid
	}
	name := strings.TrimPrefix(u.Path, "/")
	if !safeName.MatchString(name) {
		return nil, invalid
	}
	port := u.Port()
	if port == "" {
		port = "3493"
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(u.Hostname(), port), 2*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	in := bufio.NewScanner(conn)
	if u.User != nil {
		password, _ := u.User.Password()
		for _, cmd := range []string{"USERNAME " + u.User.Username(), "PASSWORD " + password} {
			if strings.ContainsAny(cmd, "\r\n") {
				return nil, invalid
			}
			if _, err := fmt.Fprintln(conn, cmd); err != nil || !in.Scan() || in.Text() != "OK" {
				return nil, invalid
			}
		}
	}
	if _, err := fmt.Fprintln(conn, "LIST VAR "+name); err != nil {
		return nil, err
	}
	if !in.Scan() || in.Text() != "BEGIN LIST VAR "+name {
		return nil, invalid
	}
	data := map[string]string{}
	for in.Scan() {
		line := in.Text()
		if line == "END LIST VAR "+name && data["ups.status"] != "" {
			return data, nil
		}
		key, raw, _ := strings.Cut(strings.TrimPrefix(line, "VAR "+name+" "), " ")
		switch key {
		case "ups.status", "ups.load", "ups.realpower", "ups.realpower.nominal", "battery.charge", "battery.runtime", "input.voltage":
			if value, err := strconv.Unquote(raw); err == nil {
				data[key] = value
			}
		}
	}
	return nil, invalid
}

func nutHandler(uri string) http.HandlerFunc {
	var mu sync.Mutex
	var next time.Time
	var data map[string]string
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if uri == "" {
			w.WriteHeader(204)
			return
		}
		mu.Lock()
		if time.Now().After(next) {
			data, _ = readUPS(uri)
			next = time.Now().Add(10 * time.Second)
		}
		result := data
		mu.Unlock()
		if result == nil {
			http.Error(w, "UPS unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}
