// Copyright (c) 2025-2026 BlackShield LDA
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/shieldled/goshieldnet/sled"
)

// source is a running video: pictures of w x h pixels in wire order, 4 bytes
// each. frames holds only the newest picture, so a slow link skips pictures
// and never lags. err is set before frames is closed.
type source struct {
	frames chan []byte
	err    error
}

func (s *source) put(frame []byte) {
	select {
	case <-s.frames: // replace the picture nobody took
	default:
	}
	s.frames <- frame // never blocks: one producer, one free slot
}

// startSource plays video, or the built-in test pattern when it is empty, until
// it ends or ctx does.
func startSource(ctx context.Context, video string, loop bool, w, h, fps int) *source {
	s := &source{frames: make(chan []byte, 1)}
	go func() {
		defer close(s.frames)
		if video == "" {
			s.pattern(ctx, w, h, fps)
			return
		}
		if err := s.ffmpeg(ctx, video, loop, w, h, fps); err != nil && ctx.Err() == nil {
			s.err = err
		}
	}()
	return s
}

// ffmpeg decodes a file, device or URL with the ffmpeg program.
func (s *source) ffmpeg(ctx context.Context, video string, loop bool, w, h, fps int) error {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	// A file is paced here, since ffmpeg decodes it as fast as it is read (its
	// own pacing, -re, delivers in bursts). A live input paces itself.
	st, err := os.Stat(video)
	isFile := err == nil && st.Mode().IsRegular()
	if isFile && loop {
		args = append(args, "-stream_loop", "-1")
	}
	fit := fmt.Sprintf("fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease:flags=area,"+
		"pad=%d:%d:(ow-iw)/2:(oh-ih)/2", fps, w, h, w, h)
	// rgb24 and not rgb0/rgba: the fourth wire byte is the white LED, not alpha.
	args = append(args, "-i", video, "-an", "-sn", "-vf", fit, "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1")
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return errors.New("-video needs the ffmpeg program in PATH; without -video a test pattern is sent")
		}
		return err
	}
	tick := time.NewTicker(time.Second / time.Duration(fps))
	defer tick.Stop()
	rgb := make([]byte, w*h*3)
	for {
		if isFile {
			<-tick.C
		}
		if _, err := io.ReadFull(out, rgb); err != nil {
			break // the end, or a failure that Wait reports
		}
		frame := make([]byte, w*h*sled.PixelWireBPP)
		for i := 0; i < w*h; i++ {
			copy(frame[i*sled.PixelWireBPP:], rgb[i*3:i*3+3])
		}
		s.put(frame)
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("ffmpeg: %w", err)
	}
	return nil
}

// pattern draws a moving plasma with a bouncing ball.
func (s *source) pattern(ctx context.Context, w, h, fps int) {
	tick := time.NewTicker(time.Second / time.Duration(fps))
	defer tick.Stop()
	radius := math.Max(1, float64(min(w, h))/8)
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		t := float64(n) / float64(fps)
		bx := bounce(t*float64(w)*0.4, float64(w)-2*radius) + radius
		by := bounce(t*float64(h)*0.7, float64(h)-2*radius) + radius
		frame := make([]byte, w*h*sled.PixelWireBPP)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				px := frame[(y*w+x)*sled.PixelWireBPP:]
				if math.Hypot(float64(x)+0.5-bx, float64(y)+0.5-by) <= radius {
					px[0], px[1], px[2] = 255, 255, 255
					continue
				}
				u, v := float64(x)/float64(w)*6, float64(y)/float64(h)*6
				p := math.Sin(u+t) + math.Sin(v+t*1.3) + math.Sin((u+v)/2+t*0.7)
				px[0], px[1], px[2] = wave(p), wave(p+2*math.Pi/3), wave(p+4*math.Pi/3)
			}
		}
		s.put(frame)
	}
}

// bounce folds a growing position into 0..span.
func bounce(pos, span float64) float64 {
	if span <= 0 {
		return 0
	}
	if pos = math.Mod(pos, 2*span); pos > span {
		pos = 2*span - pos
	}
	return pos
}

func wave(p float64) byte { return byte(90 + 90*math.Sin(p)) }

func checkFPS(fps int) error {
	if fps < 1 || fps > 120 {
		return errors.New("-fps must be 1 to 120, not " + strconv.Itoa(fps))
	}
	return nil
}
