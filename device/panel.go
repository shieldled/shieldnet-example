// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"sync"

	"github.com/shieldled/goshieldnet/sled"
	v1 "github.com/shieldled/goshieldnet/v1"
)

// envelope is the largest message the device receives, advertised in
// DEVICE_INFO and enforced by the server.
const envelope = 256 * 1024

// panel is the virtual LED panel: the state the protocol's commands act on. A
// strip is a row and its LEDs are the columns.
type panel struct {
	strips, leds int
	info         []byte // the DEVICE_INFO payload

	mu         sync.Mutex
	rgb        []byte // as received, 3 bytes per LED, before brightness
	brightness uint8
	fps        uint8
	on         bool
	frames     uint64
	commands   uint64
	dropped    uint64
	refreshed  chan struct{} // closed and replaced on each output refresh
}

func newPanel(strips, leds int) (*panel, error) {
	if strips < 1 || strips > 65535 || leds < 1 || leds > 65535 {
		return nil, fmt.Errorf("panel of %dx%d LEDs: each side must be 1 to 65535", leds, strips)
	}
	info, err := sled.EncodeDeviceInfo(envelope, uint32(strips), uint32(leds), 3, []string{"pixel"})
	if err != nil {
		return nil, err
	}
	// One message must hold a whole frame, so the panel never shows a part.
	if n := strips * leds * sled.PixelWireBPP; n > envelope-sled.PixelFrameHeader-16 {
		return nil, fmt.Errorf("panel of %dx%d LEDs: a frame does not fit one %d-byte message", leds, strips, envelope)
	}
	return &panel{
		strips: strips, leds: leds, info: info,
		rgb:        make([]byte, strips*leds*3),
		brightness: 255, fps: 30, on: true,
		refreshed: make(chan struct{}),
	}, nil
}

// refresh signals the viewers. p.mu is held.
func (p *panel) refresh() {
	p.frames++
	close(p.refreshed)
	p.refreshed = make(chan struct{})
}

// output returns what the LEDs show, and a channel closed when that changes.
func (p *panel) output() ([]byte, <-chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]byte, len(p.rgb))
	if p.on {
		for i, v := range p.rgb {
			out[i] = uint8(int(v) * int(p.brightness) / 255)
		}
	}
	return out, p.refreshed
}

// show presents a PIXEL_FRAME, or counts it as dropped.
func (p *panel) show(payload []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f, err := sled.ParsePixelFrame(payload)
	if err != nil || len(f.Pixels) > p.strips*p.leds*sled.PixelWireBPP {
		p.dropped++
		return
	}
	// The wire carries RGBW whatever the strip is; an RGB one drops the W. A
	// frame may be short: the LEDs after it keep their value.
	for i := 0; i < len(f.Pixels)/sled.PixelWireBPP; i++ {
		copy(p.rgb[i*3:i*3+3], f.Pixels[i*sled.PixelWireBPP:])
	}
	p.refresh()
}

// response is one message the device owes the controller.
type response struct {
	kind    uint32
	payload []byte
}

// handle applies one message and returns the answers to it, in order.
func (p *panel) handle(msgType uint32, num uint64, payload []byte) []response {
	kind := msgType & 0xFF // the bits above are reserved: ignored
	if kind == v1.CmdPixelFrame {
		p.show(payload)
		return nil // response-free
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.commands++

	var typed []response // a query's data, which precedes its ACK
	var detail []byte
	status := uint8(sled.AckOK)
	switch kind {
	case v1.CmdNTPServer:
		return nil // response-free, and this device does not schedule frames

	case v1.CmdPing:

	case v1.CmdSetBrightness:
		if len(payload) < 1 {
			status = sled.AckErrInvalidArg
			break
		}
		p.brightness = payload[0]
		p.refresh()

	case v1.CmdSetFPS:
		if len(payload) < 1 || payload[0] == 0 {
			status = sled.AckErrInvalidArg
			break
		}
		p.fps = payload[0]

	case v1.CmdSetMode:
		if len(payload) < 1 || payload[0] != sled.ModePixel {
			status = sled.AckErrInvalidArg
		}

	case v1.CmdOn, v1.CmdOff:
		p.on = kind == v1.CmdOn
		p.refresh()

	case v1.CmdGetMode:
		detail = []byte{sled.ModePixel, 0}
		if p.on {
			detail[1] = 1
		}

	case v1.CmdGetStatus:
		typed = []response{{v1.RespStatus, sled.EncodeStatus(sled.Status{
			Frames: p.frames, Commands: p.commands, PixelFramesDropped: p.dropped,
			Mode: sled.ModePixel, Connected: true, OutputEnabled: p.on,
			Brightness: p.brightness, TargetFPS: p.fps,
		})}}

	case v1.CmdGetDeviceInfo:
		typed = []response{{v1.RespDeviceInfo, p.info}}

	default:
		status = sled.AckErrUnknownKind
	}
	return append(typed, response{v1.RespAck, sled.EncodeAck(sled.Ack{
		OrigKind: uint8(kind), Status: status, OrigMessageNum: num, Detail: detail,
	})})
}
