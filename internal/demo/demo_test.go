// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

package demo

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadKeyRefusesAFileOthersCanRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no mode bits")
	}
	path := filepath.Join(t.TempDir(), "k.hex")
	key := bytes.Repeat([]byte{0xA5}, 32)
	if err := SaveKey(path, key); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadKey(path); err != nil || !bytes.Equal(got, key) {
		t.Fatalf("LoadKey of a 0600 file: %v", err)
	}
	for _, mode := range []os.FileMode{0o640, 0o604, 0o660} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		_, err := LoadKey(path)
		if err == nil || !strings.Contains(err.Error(), "readable by others") {
			t.Errorf("mode %04o: %v, want a refusal", mode, err)
		}
	}
}

func TestLoadKeyNeverQuotesTheKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.hex")
	short := strings.Repeat("ab", 31) // 62 hex characters
	if err := os.WriteFile(path, []byte(short+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := LoadKey(path)
	if err == nil || strings.Contains(err.Error(), short[:8]) {
		t.Fatalf("LoadKey of a short key: %v", err)
	}
}

func TestSaveKeyNeverReplacesAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.hex")
	if err := os.WriteFile(path, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveKey(path, make([]byte, 32)); err == nil {
		t.Fatal("SaveKey replaced a file")
	}
	if b, _ := os.ReadFile(path); string(b) != "old\n" {
		t.Fatalf("file now holds %q", b)
	}
}

func TestParseDeviceID(t *testing.T) {
	if _, err := ParseDeviceID(DefaultDeviceID); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"", "0908", "09080706050403020", "zz08070605040302", "090807060504030201"} {
		if _, err := ParseDeviceID(s); err == nil {
			t.Errorf("ParseDeviceID(%q) accepted", s)
		}
	}
}
