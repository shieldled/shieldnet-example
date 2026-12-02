# Usage

## Device

| Flag | Default | |
| --- | --- | --- |
| `-listen` | this host's LAN address, port 32000 | UDP address to bind; not loopback |
| `-view` | `127.0.0.1:8765` | address of the browser viewer |
| `-width`, `-height` | 128, 72 | LEDs per strip, and strips (rows) |
| `-device-id` | `0908070605040302` | 16 hex characters; must match the sender's |
| `-key` | `keys/kdev.hex` | the device's own key |
| `-same-host-demo` | off | admit a sender on this machine (demo only) |

## Sender

| Flag | Default | |
| --- | --- | --- |
| `-device` | with `-same-host-demo`, this host's LAN address, port 32000; required otherwise | device address, `host:port` |
| `-video` | a built-in test pattern | file, device or URL that ffmpeg can read |
| `-loop` | off | repeat the file for ever; a regular file only |
| `-fps` | 30 | 1 to 120 |
| `-duration` | until the video ends, or Ctrl-C | stop after this long, such as `10s` |
| `-device-id` | `0908070605040302` | must match the device's |
| `-psk-file` | `keys/psk.hex` | the PSK |
| `-provision` | | create the PSK (at `-psk-file`) and `keys/kdev.hex`, then exit; never replaces a file, and writes neither if one exists |
| `-same-host-demo` | off | drive a device on this machine (demo only) |

The sender paces a regular file itself, at `-fps`. Anything else, such as a
URL, a device or a pipe, is sent as fast as ffmpeg delivers it, and `-loop`
does nothing for it.

## Larger panels

`-width` and `-height` on the device set the size; the sender reads it from the
device. `go run ./device -same-host-demo -width 320 -height 180` is 57,600 LEDs.

Above 65,525 LEDs, raise `envelope` in `device/panel.go`, and `SendQueueMax` in
`internal/demo/demo.go` to at least `envelope` + 20: the largest message the
sender sends, with its 20-byte header, must fit `SendQueueMax`. The viewer
draws round LEDs only when each gets four pixels or more on screen.

## Troubleshooting

| Message or symptom | Cause |
| --- | --- |
| `keys/kdev.hex not found` | run `go run ./client -provision` once |
| `has mode 0644 and is readable by others` | `chmod 600` the key file |
| `already exists: provisioning never replaces a key` | the keys exist; delete both files to make new ones |
| `no LAN IPv4 address found` | connect to a network, or pass `-listen` (device) and `-device` (sender) |
| the device listens on a Docker, VM or VPN address | with no default route, the programs take the first address they find: pass `-listen` (device) and `-device` (sender) |
| `ShieldNet refuses loopback` | `-listen` names a loopback address: use the LAN address |
| `is the device running, with the same keys and device id?` | start the device first; check the keys, the address and the firewall (UDP 32000) |
| `bind: address already in use` | another device is running: use other `-listen` and `-view` ports |
| `-video needs the ffmpeg program` | install ffmpeg, or leave `-video` out |
| `frame is larger than this sender can send` | the device's envelope is above the sender's `SendQueueMax`: see Larger panels |
| the viewer says `device stopped, reconnecting` | the device process ended |
| `too many viewers` | eight browsers already watch this device |
| `open the viewer by its IP address` | the viewer answers only an IP address or `localhost`, not a host name |
| frames `skipped` in the sender's log | the link or the machine is too slow for that size and rate, or another sender has taken the panel over |
| the sender ends with `send queue full` or a timeout | another sender had taken the panel over, so the device did not answer its status query |
