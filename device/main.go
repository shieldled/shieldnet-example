// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

// Command device is a virtual ShieldLED panel: a ShieldNet device whose LEDs
// are drawn in a browser.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/shieldled/goshieldnet/sledclient"
	v1 "github.com/shieldled/goshieldnet/v1"

	"github.com/shieldled/shieldnet-example/internal/demo"
)

func main() {
	listen := flag.String("listen", "", "UDP address to bind, not loopback (default: this host's LAN address, port "+demo.DefaultPort+")")
	view := flag.String("view", "127.0.0.1:8765", "address of the browser viewer")
	width := flag.Int("width", 128, "LEDs per strip")
	height := flag.Int("height", 72, "strips")
	devHex := flag.String("device-id", demo.DefaultDeviceID, "device id, 16 hex characters")
	keyFile := flag.String("key", demo.KDevFile, "file holding this device's k_dev (hex)")
	sameHost := flag.Bool("same-host-demo", false, "admit a sender on this machine (demo only: disables the protocol's own-address check)")
	flag.Parse()

	if err := run(*listen, *view, *width, *height, *devHex, *keyFile, *sameHost); err != nil {
		log.Fatal(err)
	}
}

func run(listen, view string, width, height int, devHex, keyFile string, sameHost bool) error {
	p, err := newPanel(height, width)
	if err != nil {
		return err
	}
	id, err := demo.ParseDeviceID(devHex)
	if err != nil {
		return err
	}
	kDev, err := demo.LoadKey(keyFile)
	if err != nil {
		return err
	}
	if listen == "" {
		ip, err := demo.LANAddr()
		if err != nil {
			return err
		}
		listen = net.JoinHostPort(ip, demo.DefaultPort)
	} else if err := checkListen(listen); err != nil {
		return err
	}
	if sameHost {
		log.Print("WARNING: -same-host-demo turns off the protocol's own-address check: for a demo on one machine only")
	}
	srv, pc, err := listenDevice(listen, kDev, id, sameHost)
	clear(kDev) // the device holds its own copy
	if err != nil {
		return err
	}
	defer srv.Close()
	ln, err := net.Listen("tcp", view)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	hs := &http.Server{Handler: viewer(p), ReadHeaderTimeout: 10 * time.Second}
	go func() { failed <- hs.Serve(ln) }()
	go srv.Serve() // returns only once srv is closed; it retries a failed read
	go serve(ctx, srv, p)
	log.Printf("device %s: %dx%d LEDs on %s", devHex, width, height, pc.LocalAddr())
	log.Printf("open http://%s to see it", ln.Addr())

	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}

// checkListen refuses a loopback address: ShieldNet refuses datagrams from
// loopback, so no sender could reach the device there.
func checkListen(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("-listen %s: %w", addr, err)
	}
	if ip := net.ParseIP(host); host == "localhost" || ip != nil && ip.IsLoopback() {
		return fmt.Errorf("-listen %s: ShieldNet refuses loopback; use this host's LAN address", addr)
	}
	return nil
}

// listenDevice binds the device's UDP socket and builds the ShieldNet device on
// it. The socket goes to goshieldnet as the *net.UDPConn it is: the library
// hardens such a socket (on Linux, a spoofed ICMP cannot lower its path MTU)
// and reads whether it is IPv6-only, so it must not be wrapped.
func listenDevice(addr string, kDev, id []byte, sameHost bool) (*v1.Server, net.PacketConn, error) {
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return nil, nil, err
	}
	srv, err := newServer(pc, kDev, id, sameHost)
	if err != nil {
		pc.Close()
		return nil, nil, err
	}
	return srv, pc, nil
}

// newServer builds the ShieldNet device on conn. A device holds only its own
// k_dev, never the PSK.
func newServer(conn net.PacketConn, kDev, id []byte, sameHost bool) (*v1.Server, error) {
	// Fresh secrets at every start. The admission epoch is a random non-zero
	// number whose top eight bits are clear.
	cookieSecret, epoch := make([]byte, 32), make([]byte, 8)
	rand.Read(cookieSecret)
	rand.Read(epoch)
	epoch[0], epoch[7] = 0, epoch[7]|1

	var local []netip.Prefix // nil: a sender on this machine is admitted
	if !sameHost {
		local = sledclient.LocalPrefixes()
	}
	dev, err := v1.NewDeviceFromKDev(kDev, id, cookieSecret, epoch, local, uint64(time.Now().UnixMilli()))
	clear(cookieSecret) // the device holds its own copy
	if err != nil {
		return nil, err
	}
	srv := v1.NewServer(dev, conn)
	srv.Tuning = demo.Tuning
	srv.SendQueueMax = demo.SendQueueMax
	srv.MaxMsgPayload = envelope
	return srv, nil
}

// serve answers the admitted controller's messages until ctx ends.
func serve(ctx context.Context, srv *v1.Server, p *panel) {
	var lastGen uint32
	for ctx.Err() == nil {
		sess := srv.Primary()
		if sess == nil {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if gen, ok := srv.PrimaryGen(); ok && gen != lastGen {
			log.Printf("sender admitted from %s", sess.RemoteAddr())
			lastGen = gen
		}
		// The deadline lets the loop notice a replaced session and the end of ctx.
		_ = sess.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		msgType, num, payload, gen, err := srv.RecvAppNumGen()
		var ne net.Error
		switch {
		case err == nil:
			err := answer(srv, gen, p.handle(msgType, num, payload))
			if err != nil && !errors.Is(err, v1.ErrSessionClosed) {
				log.Printf("answer: %v", err)
			}
		case errors.Is(err, v1.ErrRejected), errors.Is(err, v1.ErrReplay):
			// One bad frame; the session survives it.
			log.Printf("frame refused: %v", err)
		case errors.As(err, &ne) && ne.Timeout():
			// Idle. A session is never ended for inactivity.
		default:
			// The session ended or was replaced (on ErrDesync the library has
			// dropped it). The device keeps listening for the next one.
			if !errors.Is(err, v1.ErrSessionClosed) && !errors.Is(err, v1.ErrNotEstablished) {
				log.Printf("session: %v", err)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// answer sends rs, in order, in the session of generation gen: the one the
// command came in. If another sender has taken over since, they go nowhere
// (ErrSessionClosed): its session numbers its messages from 1 again, so an
// answer sent there could pass for the answer to one of its own commands.
func answer(srv *v1.Server, gen uint32, rs []response) error {
	for _, r := range rs {
		if err := srv.SendAppPaddedGen(gen, r.kind, r.payload); err != nil {
			return err
		}
	}
	return nil
}
