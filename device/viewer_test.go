// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestViewerAnswersOnlyAnIPOrLocalhost(t *testing.T) {
	h := viewer(testPanel(t))
	for host, want := range map[string]int{
		"127.0.0.1:8765":      http.StatusOK,
		"localhost:8765":      http.StatusOK,
		"[::1]:8765":          http.StatusOK,
		"192.0.2.10":          http.StatusOK,
		"rebind.example:8765": http.StatusMisdirectedRequest,
		"rebind.example":      http.StatusMisdirectedRequest,
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("Host %q: %d, want %d", host, w.Code, want)
		}
	}
}

func TestViewerBoundsTheStreams(t *testing.T) {
	p := testPanel(t)
	srv := httptest.NewServer(viewer(p))
	defer srv.Close()
	size := p.strips * p.leds * 3
	for i := 0; i < maxStreams; i++ {
		resp, err := http.Get(srv.URL + "/stream")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if _, err := io.ReadFull(resp.Body, make([]byte, size)); err != nil {
			t.Fatalf("stream %d: %v", i, err)
		}
	}
	resp, err := http.Get(srv.URL + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("stream %d: %d, want %d", maxStreams+1, resp.StatusCode, http.StatusServiceUnavailable)
	}
}
