// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

// Package demo holds what the device and the sender share.
package demo

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strings"

	v1 "github.com/shieldled/goshieldnet/v1"
)

const (
	DefaultDeviceID = "0908070605040302"
	DefaultPort     = "32000"

	KeyDir   = "keys"
	PSKFile  = KeyDir + "/psk.hex"
	KDevFile = KeyDir + "/kdev.hex"

	// SendQueueMax bounds what one end queues for a peer that stopped
	// acknowledging. goshieldnet derives the effective send window from it.
	// The largest message sent, with its 20-byte header, must fit it: 20 above
	// the device's envelope (device/panel.go), so that a frame filling the
	// envelope can be sent.
	SendQueueMax = 256*1024 + 20
)

// Tuning is KCP sized for a pixel stream. Both ends must use the same values;
// the library default (RcvWnd 8) is sized for an ESP32's control traffic.
var Tuning = v1.KCPTuning{SndWnd: 256, RcvWnd: 256, NoDelay: 1, Interval: 10, Resend: 2, NC: 1}

// LANAddr returns this host's LAN IPv4 address. ShieldNet refuses loopback, so
// even a demo on one machine has to use it.
func LANAddr() (string, error) {
	// "Connecting" a UDP socket sends nothing; it asks the routing table which
	// source address this host uses to reach the outside. This is what picks the
	// real interface over the virtual ones of Docker, Hyper-V or a VPN.
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		defer c.Close()
		if ip := c.LocalAddr().(*net.UDPAddr).IP; ip.IsGlobalUnicast() {
			return ip.String(), nil
		}
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() {
			return n.IP.String(), nil
		}
	}
	return "", errors.New("no LAN IPv4 address found: connect to a network, or pass the address explicitly")
}

// ParseDeviceID decodes an 8-byte device id.
func ParseDeviceID(s string) ([]byte, error) {
	id, err := hex.DecodeString(s)
	if err != nil || len(id) != 8 {
		return nil, errors.New("-device-id must be 16 hex characters")
	}
	return id, nil
}

// LoadKey reads a 32-byte hex key from a file only its owner can read.
func LoadKey(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s not found: create the keys with `go run ./client -provision`", path)
	}
	if err != nil {
		return nil, err
	}
	// Windows has no mode bits: Go reports 0666 for every writable file there.
	if perm := st.Mode().Perm(); runtime.GOOS != "windows" && perm&0o077 != 0 {
		return nil, fmt.Errorf("%s has mode %04o and is readable by others: chmod 600 it", path, perm)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	defer clear(b)
	key, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("%s: want 64 hex characters", path) // never quote key material
	}
	return key, nil
}

// SaveKey writes a key as hex to a new file, and refuses to replace one.
func SaveKey(path string, key []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(f, hex.EncodeToString(key)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
