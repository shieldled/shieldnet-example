# ShieldNet video example

![The viewer: a 128x72 LED panel showing the test pattern, then a video](docs/media/demo.gif)

([full recording](docs/media/demo.mp4), 20 s: the test pattern, then a video sent
by a second sender, generated with ffmpeg's `mandelbrot` source)

A virtual LED device and a sender that streams video to it over ShieldNet. Both
are pure Go, built on [goshieldnet](https://github.com/shieldled/goshieldnet),
and build for Linux, macOS and Windows. Run on Linux, and the test pattern on
Windows under Wine; not yet on macOS, real Windows or two machines.

| | |
| --- | --- |
| [`device/`](device) | a virtual 128x72 LED panel, drawn in a browser |
| [`client/`](client) | the sender: a built-in test pattern, or any video ffmpeg can read |

Needs Go 1.21 or later (it fetches the 1.26.5 toolchain by itself), and
[ffmpeg](https://ffmpeg.org/download.html) in `PATH` only to send a real video.

## Run it

The commands are the same in a Unix shell, PowerShell and cmd.

```
go run ./client -provision      # once: creates keys/psk.hex and keys/kdev.hex
go run ./device -same-host      # leave it running, and open http://127.0.0.1:8765
go run ./client -same-host      # in a second terminal; Ctrl-C stops it
```

To send a video instead of the test pattern:

```
go run ./client -same-host -video movie.mp4 -loop
```

At the end the sender asks the device how many frames it showed.

## On two machines

Copy `keys/kdev.hex`, and only that, to the device's machine: a device never
holds the PSK. Leave `-same-host` out on both sides.

```
go run ./device                                 # prints the address it listens on
go run ./client -device 192.168.1.10:32000      # that address
```

The device's firewall must let UDP port 32000 in. Windows and macOS may ask the
first time.

## Documentation

- [Usage](docs/usage.md): every flag, larger panels, troubleshooting
- [How it works](docs/how-it-works.md): keys, sessions, frames and the viewer
- [Changelog](CHANGELOG.md)

## Notes

- ShieldNet refuses loopback, so even on one machine the two use the LAN
  address, which the programs find by themselves. The machine must be on a
  network. `-same-host` disables the protocol's own-address check: demo only.
- Key files must be readable by their owner only (checked on Linux and macOS;
  Windows has no mode bits, so protect the folder).
- `-width` and `-height` change the panel; the sender reads the size from the
  device. `-h` lists every flag.
- A frame the link cannot take in time is skipped, never queued. If the device
  restarts, the sender reconnects.

## License

Apache License 2.0: see [LICENSE](LICENSE).
