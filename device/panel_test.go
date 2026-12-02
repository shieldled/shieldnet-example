// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/shieldled/goshieldnet/sled"
	v1 "github.com/shieldled/goshieldnet/v1"
)

func testPanel(t *testing.T) *panel {
	t.Helper()
	p, err := newPanel(2, 3) // 2 strips of 3 LEDs
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// ackOnly checks that rs is exactly one ACK, of kind for message num, and
// returns its status.
func ackOnly(t *testing.T, rs []response, kind uint32, num uint64) uint8 {
	t.Helper()
	if len(rs) != 1 || rs[0].kind != v1.RespAck {
		t.Fatalf("got %d responses %+v, want one ACK", len(rs), rs)
	}
	a, err := sled.DecodeAck(rs[0].payload)
	if err != nil {
		t.Fatal(err)
	}
	if uint32(a.OrigKind) != kind || a.OrigMessageNum != num {
		t.Fatalf("ACK for kind %#x message %d, want kind %#x message %d", a.OrigKind, a.OrigMessageNum, kind, num)
	}
	return a.Status
}

func status(t *testing.T, p *panel) sled.Status {
	t.Helper()
	rs := p.handle(v1.CmdGetStatus, 99, nil)
	if len(rs) != 2 || rs[0].kind != v1.RespStatus || rs[1].kind != v1.RespAck {
		t.Fatalf("GET_STATUS answered with %+v, want STATUS then ACK", rs)
	}
	st, err := sled.DecodeStatus(rs[0].payload)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func pixelFrame(t *testing.T, leds int) []byte {
	t.Helper()
	pixels := make([]byte, leds*sled.PixelWireBPP)
	for i := range pixels {
		pixels[i] = byte(i)
	}
	g := sled.Geometry{Strips: 2, LEDs: 4, HasLEDs: true, Envelope: envelope} // room for 8 LEDs, so that a test can send one too many
	payload, err := sled.PixelFrameFor(g, 0, 0, 0, pixels)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestCommandsAreAcknowledged(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    uint32
		payload []byte
		want    uint8
	}{
		{"ping", v1.CmdPing, nil, sled.AckOK},
		{"brightness", v1.CmdSetBrightness, []byte{10}, sled.AckOK},
		{"brightness without a value", v1.CmdSetBrightness, nil, sled.AckErrInvalidArg},
		{"frame rate", v1.CmdSetFPS, []byte{60}, sled.AckOK},
		{"frame rate 0", v1.CmdSetFPS, []byte{0}, sled.AckErrInvalidArg},
		{"pixel mode", v1.CmdSetMode, []byte{sled.ModePixel}, sled.AckOK},
		{"another mode", v1.CmdSetMode, []byte{sled.ModePixel + 1}, sled.AckErrInvalidArg},
		{"off", v1.CmdOff, nil, sled.AckOK},
		{"unknown kind", 0x7E, nil, sled.AckErrUnknownKind},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ackOnly(t, testPanel(t).handle(tc.kind, 7, tc.payload), tc.kind, 7); got != tc.want {
				t.Fatalf("status %d, want %d", got, tc.want)
			}
		})
	}
}

func TestResponseFreeKindsGetNoAnswer(t *testing.T) {
	p := testPanel(t)
	if rs := p.handle(v1.CmdPixelFrame, 1, pixelFrame(t, 6)); rs != nil {
		t.Fatalf("PIXEL_FRAME answered with %+v", rs)
	}
	if rs := p.handle(v1.CmdNTPServer, 2, nil); rs != nil {
		t.Fatalf("NTP_SERVER answered with %+v", rs)
	}
}

func TestStatusCountsOnlyPixelFramesAsFrames(t *testing.T) {
	p := testPanel(t)
	p.handle(v1.CmdSetBrightness, 1, []byte{10})
	p.handle(v1.CmdOff, 2, nil)
	p.handle(v1.CmdOn, 3, nil)
	if st := status(t, p); st.Frames != 0 {
		t.Fatalf("Frames = %d after brightness and on/off only, want 0", st.Frames)
	}
	p.handle(v1.CmdPixelFrame, 4, pixelFrame(t, 6))
	p.handle(v1.CmdPixelFrame, 5, pixelFrame(t, 7)) // one LED too many: dropped
	st := status(t, p)
	if st.Frames != 1 || st.PixelFramesDropped != 1 {
		t.Fatalf("Frames = %d, dropped = %d; want 1 and 1", st.Frames, st.PixelFramesDropped)
	}
	if st.Brightness != 10 || !st.OutputEnabled {
		t.Fatalf("brightness %d, output %v; want 10 and on", st.Brightness, st.OutputEnabled)
	}
}

func TestOutputAppliesBrightnessAndOff(t *testing.T) {
	p := testPanel(t)
	p.handle(v1.CmdPixelFrame, 1, pixelFrame(t, 6))
	out, _ := p.output()
	if out[3] != 4 || out[4] != 5 || out[5] != 6 { // LED 1: wire bytes 4, 5, 6 (7 is W)
		t.Fatalf("LED 1 shows %v, want [4 5 6]", out[3:6])
	}
	p.handle(v1.CmdSetBrightness, 2, []byte{0})
	if out, _ := p.output(); out[4] != 0 {
		t.Fatalf("at brightness 0 LED 1 shows %v", out[3:6])
	}
	p.handle(v1.CmdSetBrightness, 3, []byte{255})
	p.handle(v1.CmdOff, 4, nil)
	if out, _ := p.output(); out[4] != 0 {
		t.Fatalf("off, LED 1 shows %v", out[3:6])
	}
}

func TestNewPanelBounds(t *testing.T) {
	for _, tc := range []struct {
		strips, leds int
		ok           bool
	}{
		{1, 1, true},
		{72, 128, true},
		{25, 2621, true},  // 65,525 LEDs: a frame fills the envelope
		{1, 65526, false}, // one LED more does not fit
		{0, 128, false},
		{72, 0, false},
		{65536, 1, false},
	} {
		if _, err := newPanel(tc.strips, tc.leds); (err == nil) != tc.ok {
			t.Errorf("newPanel(%d, %d): %v, want ok=%v", tc.strips, tc.leds, err, tc.ok)
		}
	}
}

func TestCheckListen(t *testing.T) {
	for addr, ok := range map[string]bool{
		"127.0.0.1:32000":  false,
		"127.1.2.3:32000":  false,
		"[::1]:32000":      false,
		"localhost:32000":  false,
		"192.0.2.10:32000": true,
		":32000":           true,
		"192.0.2.10":       false, // no port
	} {
		if err := checkListen(addr); (err == nil) != ok {
			t.Errorf("checkListen(%q): %v, want ok=%v", addr, err, ok)
		}
	}
}
