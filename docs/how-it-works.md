# How it works

```
 client                                              device
┌────────────────────────────┐   ShieldNet / UDP   ┌────────────────────────┐
│ source   →   sender        │ ─── PIXEL_FRAME ──► │ serve   →   panel      │
│ pattern      v1.Client     │ ◄── ACK, STATUS ─── │ v1.Server     │        │
│ or ffmpeg                  │                     │               ▼        │
└────────────────────────────┘                     │ viewer (HTTP, :8765)   │
                                                   └────────────────────────┘
```

## Keys

`client -provision` makes a random 32-byte PSK (`keys/psk.hex`) and derives from
it, with the device id, the device's own key `k_dev` (`keys/kdev.hex`). Only the
sender holds the PSK; the device gets `k_dev` and nothing else, so a stolen
device does not give away the others. Changing `-device-id` needs a new
`k_dev`.

## A session

1. The sender admits a session (`TakeControlAppPadded`). The first message it
   carries asks for the device's information.
2. The device answers with its size (strips, LEDs), its envelope (the largest
   message it can receive) and its capabilities. The sender refuses a device
   without `pixel`, and bounds its messages by the envelope.
3. The sender sends `PIXEL_FRAME` messages, compressed when that makes them
   smaller. They have no answer, so a lost session shows only as a failed send.
4. The device applies each frame whole: the panel size is checked at start
   against the envelope, so one message always holds one frame.
5. At the end the sender asks for the status. Messages are delivered in order,
   so the count it reads back covers every frame sent before.

The device answers each command in the session it came in
(`SendAppPaddedGen`), so an answer never reaches a sender that took over in
between. The device logs each admission.

## When things go wrong

| Event | What happens |
| --- | --- |
| The link is too slow | `ErrSendQueueFull`, after waiting up to 2 s for room: the sender skips that picture, and never queues a late one. Its source keeps only the newest picture |
| A frame is damaged or refused | the device logs it and goes on |
| The device restarts | the sender's frames go unanswered and are skipped. After about 10 s without an answer (`SESSION_DEAD_MS`) a send fails with `ErrSessionDead`; the sender then tries to reconnect once a second, and goes on unless the panel's size changed |
| A second sender starts | it takes the panel over. To the first sender this looks like a device restart, so about 11 s later it reconnects and takes the panel back; the two keep swapping until one stops |
| A frame is too large for the panel | counted as dropped in the status |
| A frame is too large for the sender | `ErrPayloadTooLarge`: the sender stops, since every frame is as large |

## Sizes and tuning

A frame is 4 bytes per LED on the wire (RGBW; this panel ignores the W) plus a
28-byte header, and with the 16-byte authentication tag it must fit the 256 KiB
envelope (`envelope` in `device/panel.go`): (262,144 - 28 - 16) / 4 = 65,525
LEDs at most. Both ends use the same KCP tuning (`internal/demo/demo.go`);
`SendQueueMax` bounds what is queued for a peer that stops acknowledging, and
the largest message, with its 20-byte header, must fit it.

## The viewer

`GET /stream` sends raw RGB pictures, one after another, and always the newest
one, so a slow browser skips pictures. It is plain HTTP with no login, bound to
127.0.0.1 by default: change `-view` only on a network you trust. It answers
only requests addressed to an IP address or `localhost` (a web page cannot
reach it through DNS rebinding), and at most eight streams at once.
