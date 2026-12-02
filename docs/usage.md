# Usage

## Device

| Flag | Default | |
| --- | --- | --- |
| `-listen` | this host's LAN address, port 32000 | UDP address to bind; not loopback |
| `-view` | `127.0.0.1:8765` | address of the browser viewer |
| `-width`, `-height` | 128, 72 | LEDs per strip, and strips (rows) |
| `-device-id` | `0908070605040302` | 16 hex characters; must match the sender's |
| `-key` | `keys/kdev.hex` | the device's own key |
| `-same-host` | off | admit a sender on this machine (demo only) |

## Sender

| Flag | Default | |
| --- | --- | --- |
| `-device` | with `-same-host`, this host's LAN address, port 32000; required otherwise | device address, `host:port` |
| `-video` | a built-in test pattern | file, device or URL that ffmpeg can read |
| `-loop` | off | repeat the file for ever |
| `-fps` | 30 | 1 to 120 |
| `-duration` | until the video ends, or Ctrl-C | stop after this long, such as `10s` |
| `-device-id` | `0908070605040302` | must match the device's |
| `-psk-file` | `keys/psk.hex` | the PSK |
| `-provision` | | create both keys, then exit; never replaces a file |
| `-same-host` | off | drive a device on this machine (demo only) |

## Larger panels

`-width` and `-height` on the device set the size; the sender reads it from the
device. `go run ./device -same-host -width 320 -height 180` is 57,600 LEDs.

Above 65,525 LEDs, raise both `envelope` in `device/panel.go` and
`SendQueueMax` in `internal/demo/demo.go`, to the same value or more. The
viewer draws round LEDs only when each gets four pixels or more on screen.

## Troubleshooting

| Message or symptom | Cause |
| --- | --- |
| `keys/kdev.hex not found` | run `go run ./client -provision` once |
| `has mode 0644 and is readable by others` | `chmod 600` the key file |
| `no LAN IPv4 address found` | connect to a network, or pass `-listen` (device) and `-device` (sender) |
| `is the device running, with the same keys and device id?` | start the device first; check the keys, the address and the firewall (UDP 32000) |
| `bind: address already in use` | another device is running: use other `-listen` and `-view` ports |
| `-video needs the ffmpeg program` | install ffmpeg, or leave `-video` out |
| the viewer says `device stopped, reconnecting` | the device process ended |
| frames `skipped` in the sender's log | the link or the machine is too slow for that size and rate |
