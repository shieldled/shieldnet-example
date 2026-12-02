// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shieldled/goshieldnet/sled"
	"github.com/shieldled/goshieldnet/sledclient/sledclienttest"
	v1 "github.com/shieldled/goshieldnet/v1"

	"github.com/shieldled/shieldnet-example/internal/demo"
)

// connectTo starts an in-process device with this geometry and connects a
// sender to it. It skips without a LAN address, and fails then when CI is set.
func connectTo(t *testing.T, info sledclienttest.DeviceInfo) (*sender, *sledclienttest.Device) {
	t.Helper()
	info.BPP, info.Caps = 3, []string{"pixel"}
	d := sledclienttest.New(t, sledclienttest.Options{DeviceInfo: &info, EnforceEnvelope: true})
	s := &sender{device: d.Addr, psk: d.PSK, id: d.ID[:], sameHost: true}
	if err := s.connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.cli.Close() })
	return s, d
}

// oneFrame is a source that yields one picture of random, so incompressible,
// pixels, then ends.
func oneFrame(leds int) *source {
	frame := make([]byte, leds*sled.PixelWireBPP)
	rand.Read(frame)
	src := &source{frames: make(chan []byte, 1)}
	src.frames <- frame
	close(src.frames)
	return src
}

// The largest panel the device allows, 65,525 LEDs, fills the 256 KiB
// envelope; its frames must go out whole, uncompressed.
func TestFullEnvelopeFrameIsSent(t *testing.T) {
	const strips, leds = 25, 2621 // 65,525 LEDs: (262144 - 28 - 16) / 4
	s, d := connectTo(t, sledclienttest.DeviceInfo{Envelope: 256 * 1024, Strips: strips, LEDs: leds})
	if err := s.stream(context.Background(), oneFrame(strips*leds)); err != nil {
		t.Fatal(err)
	}
	if s.sent != 1 || s.skipped != 0 {
		t.Fatalf("%d sent, %d skipped; want 1 sent", s.sent, s.skipped)
	}
	want := sled.PixelFrameHeader + strips*leds*sled.PixelWireBPP
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		for _, r := range d.Received() {
			if r.Kind == v1.CmdPixelFrame {
				if len(r.Payload) != want {
					t.Fatalf("the device received %d bytes, want %d", len(r.Payload), want)
				}
				return
			}
		}
	}
	t.Fatal("the device received no frame")
}

// A frame larger than the sender can send ends the stream with
// ErrPayloadTooLarge: every frame is as large, so a new session cannot help.
func TestStreamStopsOnPayloadTooLarge(t *testing.T) {
	// The device's envelope (1 MiB) is above the sender's own limit.
	const strips, leds = 100, 1000
	s, _ := connectTo(t, sledclienttest.DeviceInfo{Envelope: 1 << 20, Strips: strips, LEDs: leds})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := s.stream(ctx, oneFrame(strips*leds))
	if !errors.Is(err, v1.ErrPayloadTooLarge) {
		t.Fatalf("stream: %v, want ErrPayloadTooLarge", err)
	}
}

func TestProvisionWritesAMatchingPair(t *testing.T) {
	dir := t.TempDir()
	psk, kdev := filepath.Join(dir, "a", "psk.hex"), filepath.Join(dir, "b", "kdev.hex")
	id := []byte{9, 8, 7, 6, 5, 4, 3, 2}
	if err := provisionKeys(id, psk, kdev); err != nil {
		t.Fatal(err)
	}
	p, err := demo.LoadKey(psk)
	if err != nil {
		t.Fatal(err)
	}
	k, err := demo.LoadKey(kdev)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(k, v1.DeriveKDev(p, id)) {
		t.Fatal("the k_dev is not derived from the PSK")
	}
}

// With one of the two files already there, provisioning writes nothing: a new
// PSK beside an old k_dev would not match it.
func TestProvisionRefusesHalfAPair(t *testing.T) {
	dir := t.TempDir()
	psk, kdev := filepath.Join(dir, "psk.hex"), filepath.Join(dir, "kdev.hex")
	if err := os.WriteFile(kdev, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := provisionKeys([]byte{9, 8, 7, 6, 5, 4, 3, 2}, psk, kdev); err == nil {
		t.Fatal("provisioning went on beside an existing k_dev")
	}
	if _, err := os.Stat(psk); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a PSK was written beside the old k_dev (stat: %v)", err)
	}
}

// Stopped while it waits to reconnect, the sender reports that it stopped, so
// that it does not go on to ask a dead session for the device's status.
func TestReconnectEndsWhenStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (&sender{}).reconnect(ctx); !errors.Is(err, errStopped) {
		t.Fatalf("reconnect: %v, want errStopped", err)
	}
}
