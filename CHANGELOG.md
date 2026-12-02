# Changelog

All notable changes to this example are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [1.0.0] - 2026-12-02

### Added

- `device`: a virtual LED panel (128x72 by default) that a ShieldNet sender
  drives. It answers the pixel, brightness, frame rate, mode, on/off, status and
  device information commands, each in the session it came in, and draws its
  LEDs in a browser.
- `client`: a sender that streams a built-in test pattern, or any video ffmpeg
  can read, at a chosen frame rate. It skips a frame the link cannot take in
  time, reconnects when the session is lost, and at the end asks the device how
  many frames it showed.
- `client -provision`: creates the sender's PSK and the device's own key.
- Documentation in `docs/`, a recording of the viewer, and a security policy.
- Tests, and CI that runs them with staticcheck and govulncheck.
- Built on goshieldnet 1.2.0, with Go 1.26.11 by default.

[1.0.0]: https://github.com/shieldled/shieldnet-example/releases/tag/v1.0.0
