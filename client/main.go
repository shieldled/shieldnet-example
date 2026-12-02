// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

// Command client streams video to a ShieldNet device.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/shieldled/goshieldnet/sled"
	"github.com/shieldled/goshieldnet/sledclient"
	v1 "github.com/shieldled/goshieldnet/v1"

	"github.com/shieldled/shieldnet-example/internal/demo"
)

const replyTimeout = 5 * time.Second

func main() {
	provision := flag.Bool("provision", false, "create the PSK (-psk-file) and the k_dev of -device-id ("+demo.KDevFile+"), then exit")
	device := flag.String("device", "", "device address host:port (default with -same-host-demo: this host's LAN address, port "+demo.DefaultPort+")")
	devHex := flag.String("device-id", demo.DefaultDeviceID, "device id, 16 hex characters")
	pskFile := flag.String("psk-file", demo.PSKFile, "file holding the PSK (hex)")
	sameHost := flag.Bool("same-host-demo", false, "drive a device on this machine (demo only: disables the protocol's own-address check)")
	video := flag.String("video", "", "file or URL to stream, decoded by ffmpeg (default: a built-in test pattern)")
	loop := flag.Bool("loop", false, "repeat the -video file for ever")
	fps := flag.Int("fps", 30, "frames per second")
	duration := flag.Duration("duration", 0, "stop after this long, such as 10s (default: at the end of the video, or Ctrl-C)")
	flag.Parse()

	if err := run(*provision, *device, *devHex, *pskFile, *sameHost, *video, *loop, *fps, *duration); err != nil {
		log.Fatal(err)
	}
}

func run(provision bool, device, devHex, pskFile string, sameHost bool, video string, loop bool, fps int, duration time.Duration) error {
	id, err := demo.ParseDeviceID(devHex)
	if err != nil {
		return err
	}
	if provision {
		return provisionKeys(id, pskFile, demo.KDevFile)
	}
	if err := checkFPS(fps); err != nil {
		return err
	}
	if device == "" {
		if !sameHost {
			return errors.New("-device is required (or -same-host-demo, for a device on this machine)")
		}
		ip, err := demo.LANAddr()
		if err != nil {
			return err
		}
		device = net.JoinHostPort(ip, demo.DefaultPort)
	}
	psk, err := demo.LoadKey(pskFile)
	if err != nil {
		return err
	}
	defer clear(psk)
	if sameHost {
		log.Print("WARNING: -same-host-demo turns off the protocol's own-address check: for a demo on one machine only")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, duration)
		defer cancel()
	}
	s := &sender{device: device, psk: psk, id: id, sameHost: sameHost}
	if err := s.connect(); err != nil {
		return fmt.Errorf("%s: %w (is the device running, with the same keys and device id?)", device, err)
	}
	defer func() { s.cli.Close() }()
	log.Printf("connected to %s: %dx%d LEDs", device, s.geom.LEDs, s.geom.Strips)

	src := startSource(ctx, video, loop, int(s.geom.LEDs), int(s.geom.Strips), fps)
	err = s.stream(ctx, src)
	if errors.Is(err, errStopped) {
		log.Printf("%d frames sent, %d skipped; stopped while reconnecting", s.sent, s.skipped)
		return nil
	}
	if err != nil {
		return err
	}
	return s.report()
}

// provisionKeys creates the fleet PSK, which only senders hold, and derives the
// one key the device gets. It writes both files or neither: a PSK and a k_dev
// from different runs would not match.
func provisionKeys(id []byte, pskFile, kdevFile string) error {
	for _, f := range []string{pskFile, kdevFile} {
		if _, err := os.Lstat(f); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s already exists: provisioning never replaces a key (delete both files to start again)", f)
		}
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			return err
		}
	}
	psk := make([]byte, 32)
	rand.Read(psk)
	defer clear(psk)
	kDev := v1.DeriveKDev(psk, id)
	defer clear(kDev)
	if err := demo.SaveKey(pskFile, psk); err != nil {
		return err
	}
	if err := demo.SaveKey(kdevFile, kDev); err != nil {
		return err
	}
	log.Printf("wrote %s (sender only) and %s (copy it to the device)", pskFile, kdevFile)
	return nil
}

// sender drives one device.
type sender struct {
	device   string
	psk, id  []byte
	sameHost bool

	cli           *v1.Client
	geom          sled.Geometry
	sent, skipped int
}

// connect admits a new session and reads the device's geometry in it, which a
// sender must do before its first frame.
func (s *sender) connect() error {
	var local []netip.Prefix // nil: a device on this machine is accepted
	if !s.sameHost {
		local = sledclient.LocalPrefixes()
	}
	cli, err := v1.NewClient(s.device, s.psk, s.id, local)
	if err != nil {
		return err
	}
	cli.Tuning = demo.Tuning
	cli.SendQueueMax = demo.SendQueueMax
	cli.MaxMsgPayload = demo.SendQueueMax // what it receives, and also caps what it sends
	geom, err := admit(cli)
	if err != nil {
		cli.Close()
		return err
	}
	if s.cli != nil {
		s.cli.Close()
	}
	s.cli, s.geom = cli, geom
	return nil
}

func admit(cli *v1.Client) (sled.Geometry, error) {
	var g sled.Geometry
	if err := cli.TakeControlAppPadded(v1.CmdGetDeviceInfo, nil); err != nil {
		return g, err
	}
	payload, err := await(cli, v1.CmdGetDeviceInfo, v1.RespDeviceInfo)
	if err != nil {
		return g, err
	}
	fields, err := sled.DecodeDeviceInfo(payload)
	if err != nil {
		return g, err
	}
	if !sled.HasCapability(fields, "pixel") {
		return g, errors.New("the device does not accept pixel frames")
	}
	if g, err = sled.DecodeGeometry(fields); err != nil {
		return g, err
	}
	// A message larger than the device can buffer would end the session.
	return g, cli.SetPeerReceiveBound(int(g.Envelope))
}

// await reads the answer to the query just sent.
func await(cli *v1.Client, kind, want uint32) ([]byte, error) {
	r, err := sledclient.Await(cli, cli.LastTxNum(), uint8(kind), time.Now().Add(replyTimeout), log.Printf)
	if err != nil {
		return nil, err
	}
	if err := r.Err(); err != nil {
		return nil, err
	}
	if r.Kind != want {
		return nil, errors.New("the device acknowledged a query without answering it")
	}
	return r.Typed, nil
}

// stream sends src's pictures until it ends or ctx does, and reconnects when
// the session is lost.
func (s *sender) stream(ctx context.Context, src *source) error {
	limit, err := sled.FrameLimit(s.geom)
	if err != nil {
		return err
	}
	if full := int(s.geom.Strips) * int(s.geom.LEDs) * sled.PixelWireBPP; limit < full {
		log.Printf("the device receives %d of a frame's %d bytes: the last LEDs stay as they are", limit, full)
	}
	logTick := time.NewTicker(5 * time.Second)
	defer logTick.Stop()
	for n := int64(0); ; n++ {
		var pixels []byte
		var ok bool
		for pixels == nil {
			select {
			case <-ctx.Done():
				return nil
			case <-logTick.C:
				log.Printf("%d frames sent, %d skipped", s.sent, s.skipped)
			case pixels, ok = <-src.frames:
				if !ok {
					return src.err
				}
			}
		}
		// No timestamps: the device shows each frame as it arrives.
		payload, err := sled.PixelFrameFor(s.geom, n, 0, 0, pixels[:min(limit, len(pixels))])
		if err != nil {
			return err
		}
		switch err := s.cli.SendAppCompressed(v1.CmdPixelFrame, payload); {
		case err == nil:
			s.sent++
		case errors.Is(err, v1.ErrSendQueueFull):
			// The link or the device is behind. Skip this picture: queueing it
			// would only show it late.
			s.skipped++
		case errors.Is(err, v1.ErrPayloadTooLarge):
			// Every frame is as large: a new session would not help.
			return fmt.Errorf("a %d-byte frame is larger than this sender can send (SendQueueMax in internal/demo/demo.go): %w", len(payload), err)
		default:
			log.Printf("session lost: %v", err)
			if err := s.reconnect(ctx); err != nil {
				return err
			}
		}
	}
}

// errStopped reports that the sender was stopped before the device came back.
var errStopped = errors.New("stopped while reconnecting")

func (s *sender) reconnect(ctx context.Context) error {
	was := s.geom
	for {
		// Wait first: an attempt right after a loss would only race the cause.
		select {
		case <-ctx.Done():
			return errStopped
		case <-time.After(time.Second):
		}
		err := s.connect()
		if err == nil {
			break
		}
		log.Printf("reconnect: %v", err)
	}
	if s.geom != was {
		return errors.New("the device came back with another geometry")
	}
	log.Print("reconnected")
	return nil
}

// report asks the device what it showed. The stream is in order, so the answer
// also proves that every frame sent before it arrived.
func (s *sender) report() error {
	log.Printf("%d frames sent, %d skipped", s.sent, s.skipped)
	if err := s.cli.SendAppPadded(v1.CmdGetStatus, nil); err != nil {
		return err
	}
	payload, err := await(s.cli, v1.CmdGetStatus, v1.RespStatus)
	if err != nil {
		return err
	}
	st, err := sled.DecodeStatus(payload)
	if err != nil {
		return err
	}
	log.Printf("device: %d frames shown, %d dropped since it started", st.Frames, st.PixelFramesDropped)
	return nil
}
