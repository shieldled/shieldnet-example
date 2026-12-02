// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net"
	"syscall"
	"testing"
)

// The device's socket must reach goshieldnet unwrapped: only then does the
// library set IP_PMTUDISC_PROBE on it, so that a spoofed ICMP "fragmentation
// needed" cannot lower the path MTU.
func TestDeviceSocketIgnoresICMPPathMTU(t *testing.T) {
	srv, pc, err := listenDevice("127.0.0.1:0", testKey(), testID(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	uc, ok := pc.(*net.UDPConn)
	if !ok {
		t.Fatalf("the device socket is a %T, not a *net.UDPConn", pc)
	}
	rc, err := uc.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var got int
	var serr error
	if err := rc.Control(func(fd uintptr) {
		got, serr = syscall.GetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MTU_DISCOVER)
	}); err != nil {
		t.Fatal(err)
	}
	if serr != nil {
		t.Fatal(serr)
	}
	if got != syscall.IP_PMTUDISC_PROBE {
		t.Fatalf("IP_MTU_DISCOVER = %d, want IP_PMTUDISC_PROBE (%d)", got, syscall.IP_PMTUDISC_PROBE)
	}
}
