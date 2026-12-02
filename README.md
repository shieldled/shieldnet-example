# ShieldNet video example

![The viewer: a 128x72 LED panel showing the test pattern, then a video](docs/media/demo.gif)

([full recording](docs/media/demo.mp4), 20 s: the test pattern, then a video sent
by a second sender, generated with ffmpeg's `mandelbrot` source)

A virtual LED device and a sender that streams video to it over ShieldNet. Both
are pure Go, built on [goshieldnet](https://github.com/shieldled/goshieldnet).
Tested on Linux, on one machine. CI also builds them for macOS and Windows,
where they have not been run.

| | |
| --- | --- |
| [`device/`](device) | a virtual 128x72 LED panel, drawn in a browser |
| [`client/`](client) | the sender: a built-in test pattern, or any video ffmpeg can read |

Needs Go 1.21 or later: an older Go than 1.26.11 downloads Go 1.26.11 by
itself (the `toolchain` line of `go.mod`), unless GOTOOLCHAIN=local, as
distribution Go packages often set. [ffmpeg](https://ffmpeg.org/download.html)
must be in `PATH` only to send a real video.

## Run it

The commands are the same in a Unix shell, PowerShell and cmd. Once, create
`keys/psk.hex` and `keys/kdev.hex`:

```
go run ./client -provision
```

Start the device, leave it running, and open http://127.0.0.1:8765:

```
go run ./device -same-host-demo
```

In a second terminal, start the sender; Ctrl-C stops it:

```
go run ./client -same-host-demo
```

To send a video instead of the test pattern:

```
go run ./client -same-host-demo -video movie.mp4 -loop
```

At the end the sender asks the device how many frames it showed.

## On two machines (not tested yet)

On the device's machine, in a checkout of this repository:

1. Copy `keys/kdev.hex` from the sender's machine into the checkout's `keys/`
   folder, and only that file: a device never holds the PSK.
2. On Linux and macOS, make it readable by you only: `chmod 700 keys` and
   `chmod 600 keys/kdev.hex`. The device refuses a key file that others can
   read. Windows has no such check: keep the folder private.
3. Start the device without `-same-host-demo`. It prints the address it listens
   on:

   ```
   go run ./device
   ```

On the sender's machine, give that address (`192.0.2.10` stands for it here),
again without `-same-host-demo`:

```
go run ./client -device 192.0.2.10:32000
```

The device's firewall must let UDP port 32000 in. Windows and macOS may ask the
first time. The viewer is on the device's machine, at http://127.0.0.1:8765.
If `-device-id` is changed, it must be the same on both sides, and the keys
must be provisioned for it.

## Documentation

- [Usage](docs/usage.md): every flag, larger panels, troubleshooting
- [How it works](docs/how-it-works.md): keys, sessions, frames and the viewer
- [Changelog](CHANGELOG.md)
- [Security policy](SECURITY.md)

## Notes

- ShieldNet refuses loopback, so even on one machine the two use the LAN
  address, which the programs find by themselves. The machine must be on a
  network. `-same-host-demo` disables the protocol's own-address check: demo only.
- Key files must be readable by their owner only (checked on Linux and macOS;
  Windows has no mode bits, so protect the folder).
- `-width` and `-height` change the panel; the sender reads the size from the
  device. `-h` lists every flag.
- A frame the link cannot take in time is skipped, never queued. If the device
  restarts, the sender notices after about 10 s and reconnects.
- A second sender takes the panel over. The first cannot tell this from a
  device restart, so it reconnects and takes the panel back: two senders swap
  about every 11 s. Stop one to hand over.

## License

Apache License 2.0: see [LICENSE](LICENSE).
