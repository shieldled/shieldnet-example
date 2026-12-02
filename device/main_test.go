// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/rand"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/shieldled/goshieldnet/sled"
	"github.com/shieldled/goshieldnet/sledclient/sledclienttest"
	v1 "github.com/shieldled/goshieldnet/v1"

	"github.com/shieldled/shieldnet-example/internal/demo"
)

// startDevice runs a device on this host's LAN address (ShieldNet refuses
// loopback) and returns its address and the PSK its k_dev comes from. It skips
// without a LAN address, and fails then when CI is set.
func startDevice(t *testing.T) (*v1.Server, string, []byte) {
	t.Helper()
	ip := sledclienttest.LANIPv4(t)
	psk := make([]byte, 32)
	rand.Read(psk)
	srv, pc, err := listenDevice(net.JoinHostPort(ip, "0"), v1.DeriveKDev(psk, testID()), testID(), true)
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve()
	t.Cleanup(func() { srv.Close() })
	return srv, pc.LocalAddr().String(), psk
}

// admitSender admits a sender whose first message is a PING.
func admitSender(t *testing.T, addr string, psk []byte) *v1.Client {
	t.Helper()
	cli, err := v1.NewClient(addr, psk, testID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cli.Close() })
	cli.Tuning = demo.Tuning
	if err := cli.TakeControlAppPadded(v1.CmdPing, nil); err != nil {
		t.Fatal(err)
	}
	return cli
}

// recvCommand reads one command on the device, as serve does.
func recvCommand(t *testing.T, srv *v1.Server) (uint64, uint32) {
	t.Helper()
	sess := srv.Primary()
	if sess == nil {
		t.Fatal("no session")
	}
	_ = sess.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, num, _, gen, err := srv.RecvAppNumGen()
	if err != nil {
		t.Fatal(err)
	}
	return num, gen
}

func ackOf(num uint64) []response {
	return []response{{v1.RespAck, sled.EncodeAck(sled.Ack{OrigKind: v1.CmdPing, Status: sled.AckOK, OrigMessageNum: num})}}
}

// A sender that takes over between a command and its answer must not receive
// the answer to the other sender's command.
func TestAnswerGoesOnlyToTheAskingSession(t *testing.T) {
	srv, addr, psk := startDevice(t)
	admitSender(t, addr, psk)
	numA, genA := recvCommand(t, srv)
	b := admitSender(t, addr, psk) // takes over from the first sender
	numB, genB := recvCommand(t, srv)
	if genA == genB {
		t.Fatalf("both senders in generation %d", genA)
	}

	if err := answer(srv, genA, ackOf(numA)); !errors.Is(err, v1.ErrSessionClosed) {
		t.Fatalf("answer in the replaced session: %v, want ErrSessionClosed", err)
	}
	_ = b.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if kind, payload, err := b.RecvApp(); err == nil {
		t.Fatalf("the new sender received kind %#x (%x), meant for the old one", kind, payload)
	}

	if err := answer(srv, genB, ackOf(numB)); err != nil {
		t.Fatal(err)
	}
	_ = b.SetReadDeadline(time.Now().Add(2 * time.Second))
	kind, payload, err := b.RecvApp()
	if err != nil {
		t.Fatal(err)
	}
	ack, err := sled.DecodeAck(payload)
	if err != nil || kind != v1.RespAck || ack.OrigMessageNum != numB {
		t.Fatalf("got kind %#x, %+v, %v; want the ACK of message %d", kind, ack, err, numB)
	}
}
