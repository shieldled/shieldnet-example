# Changelog

All notable changes to this example are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

- `device`: a virtual LED panel (128x72 by default) that a ShieldNet sender
  drives. It answers the pixel, brightness, frame rate, mode, on/off, status and
  device information commands, and draws its LEDs in a browser.
- `client`: a sender that streams a built-in test pattern, or any video ffmpeg
  can read, at a chosen frame rate. It skips a frame the link cannot take in
  time, reconnects when the session is lost, and at the end asks the device how
  many frames it showed.
- `client -provision`: creates the sender's PSK and the device's own key.
- Documentation in `docs/`, and a recording of the viewer.
- Built on goshieldnet 1.2.0.
