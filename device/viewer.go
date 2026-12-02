// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

package main

import (
	_ "embed"
	"html/template"
	"net"
	"net/http"
	"strings"
	"time"
)

//go:embed viewer.html
var viewerHTML string

var viewerTmpl = template.Must(template.New("viewer").Parse(viewerHTML))

// maxStreams bounds the browsers that watch at once: each costs a copy of the
// panel at every picture.
const maxStreams = 8

// viewer serves the page that draws the panel, and the stream behind it: raw
// RGB pictures, one after the other, each the newest at the time it is sent.
func viewer(p *panel) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = viewerTmpl.Execute(w, map[string]int{"Width": p.leds, "Height": p.strips})
	})
	streams := make(chan struct{}, maxStreams)
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		select {
		case streams <- struct{}{}:
			defer func() { <-streams }()
		default:
			http.Error(w, "too many viewers", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		rc := http.NewResponseController(w)
		for {
			rgb, refreshed := p.output()
			_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := w.Write(rgb); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
			select {
			case <-refreshed:
			case <-r.Context().Done():
				return
			}
		}
	})
	return hostCheck(mux)
}

// hostCheck answers only a request addressed to an IP address or to localhost.
// A web page whose own name its owner points at 127.0.0.1 (DNS rebinding) is
// refused, because the browser sends that name.
func hostCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		if host != "localhost" && net.ParseIP(host) == nil {
			http.Error(w, "open the viewer by its IP address", http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}
