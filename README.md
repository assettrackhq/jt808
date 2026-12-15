# jt808

[![Go Reference](https://pkg.go.dev/badge/github.com/assettrackhq/jt808.svg)](https://pkg.go.dev/github.com/assettrackhq/jt808)
[![CI](https://github.com/assettrackhq/jt808/actions/workflows/ci.yml/badge.svg)](https://github.com/assettrackhq/jt808/actions/workflows/ci.yml)
[![Licence](https://img.shields.io/badge/licence-Apache--2.0-blue.svg)](LICENSE)

JT/T 808, JT/T 1078, T/JSATL12 and two vendor dialects in Go, with no dependencies.

The Chinese vehicle-terminal protocol and the standards layered on it: the video
extensions every dashcam speaks, the active-safety standard every AI dashcam speaks, and
the bus-dispatch messages Streamax terminals add to it, and the location addition
Jimi IoT's JC cameras add to it.
Written for a platform that takes telemetry, alarms and video evidence off cameras and
keeps doing it for years without allocating.

```bash
go get github.com/assettrackhq/jt808
```

```go
srv := server.New(server.Config{
    Addr: ":8808",
    OnOpen:  func(s *server.Session) { s.Data = new(jt808.Location) },
    OnMessage: func(s *server.Session, m *jt808.Message) {
        if m.Header.ID != jt808.MsgLocation {
            return
        }
        loc := s.Data.(*jt808.Location)
        if err := loc.Decode(m.Body); err != nil {
            return
        }
        lat, lon := loc.Degrees()
        log.Printf("%s at %f,%f", s.Ident(), lat, lon)
    },
})
log.Fatal(srv.ListenAndServe())
```

## Hostile input

Every listener bounds what one connection can make it hold, and a panic in the library or in
a callback ends that connection and nothing else; it is logged through `Config.Logger`.

- `server.Config.Admit` is asked for the terminal number of every incoming message, before the
  session joins the server and before any fragment is buffered. Returning false drops the message
  and closes the connection; nil admits every terminal. It runs on the connection's goroutine
  and must not block, so it should read an in-memory allowlist.
- `server.Config.MaxAssembled` bounds a message rebuilt from fragments. One past it is answered
  with a failure result, so the terminal stops resending it.
- `attach.Config` has `MaxFile`, `MaxFiles`, `MaxUpload` and `MaxRuns`: the size of one file,
  files per connection, bytes buffered per connection, and disjoint runs per file. A packet past
  any of them, or past the size the camera declared, closes the connection; what arrived stays
  in the `Upload` handed to `OnDone`.
- `stream.Config.MaxChannels` bounds the channels reassembled at once on one connection.

## Packages

| Package | What is in it |
|---|---|
| `jt808` | Framing, headers, message bodies, the alarm word, BCD clocks and terminal numbers. No sockets. |
| `jt808/server` | The platform side of the instruction channel: sessions, automatic replies, commands that wait for an answer, fragment reassembly. |
| `jt808/terminal` | The device side. Registration, authentication, reporting, answering the platform — enough to test a platform without hardware. |
| `jt808/jsatl` | T/JSATL12: the five alarm extensions, the alarm number, and the attachment conversation (0x9208, 0x1210–0x1212, 0x9212). |
| `jt808/streamax` | The Streamax bus-dispatch dialect: stop arrivals and passenger counts, driver attendance, violations, running plans and passenger signs (`0x0B01`–`0x0B0D`, `0x8B01`–`0x8B0D`), and five additions to `0x0200`. |
| `jt808/jimi` | The Jimi IoT (Concox) dialect: the `0xE8` addition to `0x0200` — upload mode, battery and supply, the device status list, and the driver-behaviour and ADAS alarm codes. |
| `jt808/attach` | The attachment channel server: a camera dials it after a 0x9208 and uploads an alarm's photos and clips. |
| `jt808/stream` | The JT/T 1078 media channel: the packet a camera pushes video in, its three header layouts in both editions, frame reassembly, and the listener that yields whole pictures. |

## Commands

| Command | What it is for |
|---|---|
| `cmd/fake-camera` | A camera that does not exist: it registers, drives a loop around a city, raises T/JSATL12 alarms, answers a `0x9101` by dialling the media server and pushing JT/T 1078 video that ffmpeg generates, and after a `0x9206` uploads a clip off its card over FTP. It is how a platform is tried before hardware arrives. |
| `cmd/loadgen` | N cameras on real sockets at once, to find out how many one server holds. |

```bash
go run ./cmd/fake-camera -addr 127.0.0.1:8808 -ident 869951030000001
go run ./cmd/loadgen -n 1000 -addr 127.0.0.1:8808 -ramp 20s -dur 60s
```

Both are built on `jt808/terminal` and `jt808/stream`, so every message in the table
above has a device-side implementation you can drive from a command line, not only a
test.

## What it does not do

No transcoding and no muxing: `jt808/stream` reads the JT/T 1078 media channel and hands
over whole H.264 frames, and what becomes of them — HLS, FLV, a file — is the
application's decision. No UDP, no RSA-encrypted bodies, no message store, no database. Messages outside the list below travel through the server
as an id and a body for the application to read.

Implemented: `0x0001` `0x0002` `0x0003` `0x0100` `0x0102` `0x0104` `0x0200` `0x0704`
`0x0801` `0x0805` `0x1003` `0x1205` `0x1206` `0x120F` `0x1210` `0x1211` `0x1212` `0x1215`
`0x8001` `0x8100` `0x8103` `0x8104` `0x8105` `0x8106` `0x8300` `0x8800` `0x8801` `0x9003`
`0x9101` `0x9102` `0x9105` `0x9201` `0x9202` `0x9205` `0x9206` `0x9207` `0x9208` `0x920F`
`0x9212` `0x9215` `0x9301` to `0x9306`, the plain and video location additions with `0x18` driving behaviour,
the JT/T 1078 settings `0x0075` to `0x007C`, both editions of the media packet header, and
the five T/JSATL12 extensions `0x64` `0x65` `0x66` `0x67` `0x70`.

## The Streamax bus dialect

`jt808/streamax` is not a standard. It is the bus-dispatch extension Streamax terminals
speak on top of JT/T 808 — twenty-two messages and five location additions, for city
buses on fixed routes: arriving at and leaving a stop with the passengers counted off each
door, entering and leaving a depot, driver sign-on and attendance, speeding and
off-route violations with the threshold that was broken, the running plan for the day, and
the text on the passenger sign.

Terminal: `0x0B01` `0x0B02` `0x0B03` `0x0B04` `0x0B05` `0x0B06` `0x0B07` `0x0B08` `0x0B09`
`0x0B0A` `0x0B0B` `0x0B0D`. Platform: `0x8B01` `0x8B02` `0x8B03` `0x8B05` `0x8B06`
`0x8B07` `0x8B09` `0x8B0A` `0x8B0C` `0x8B0D`. Additions to `0x0200`: `0x14` video alarm
word, `0x15` driving exception and fatigue, `0x16` route code, `0x17` service type, `0xE4`
speed limit in force.

Read the additions only from a device you know speaks the dialect. Four of those five ids
are ids JT/T 1078 also uses, and on two of them — `0x14` and `0x16` — the two readings are
four bytes each and cannot be told apart. That is why nothing here is wired into the root
decoder: the accessors are called by an application that already knows what the device is.

```go
if route, ok := streamax.Route(loc); ok {
    log.Printf("%s is on route %d", s.Ident(), route)
}

var stop streamax.StationEvent
if m.Header.ID == streamax.MsgStationEvent && stop.Decode(m.Body) == nil {
    log.Printf("%d boarding at stop %d", stop.Persons, stop.StationID)
}
```

## The Jimi IoT dialect

`jt808/jimi` is not a standard either. It is the single location addition Jimi IoT
(Concox) JC-series cameras add to a `0x0200` report: `0xE8`, whose first two bytes say
what the rest is. Three values carry telemetry — `0x2002` how the report reached the
platform and whether it was held on the device first, `0x2003` the battery grade, the
cell and supply voltages and the modem's signal, `0x2005` a list of device status items.
Any other value is an alarm code, standing alone with no payload: the driver-behaviour
and ADAS events the standard has no code for, from harsh braking to the panic button.

Everything else these cameras speak is ordinary: `0x0200` as the standard defines it, and
video over JT/T 1078. `JC181` `JC182` `JC371` `JC450` `JC451` speak it, and `jimi.Speaks`
reports whether a model name is one of them. `JC400` and `JC261` are a different family
altogether — they speak GT06, which shares no envelope with 808, so nothing here applies
to them.

The layout was read from Traccar, the only open implementation, and **no JC capture was
available to check it against**; the package comment names the two readings that are
doubtful. Media is a third channel: the camera POSTs files over HTTP rather than sending
them on this socket, so no part of it is in this library.

```go
if jimi.Speaks(model) {
    if s, ok := jimi.Power(loc); ok {
        log.Printf("%s: cell %.2f V, supply %.2f V, signal %d", ident, s.Battery, s.External, s.RSSI)
    }
    if code, ok := jimi.Alarm(loc); ok && code == jimi.AlarmSOS {
        log.Printf("%s: panic button", ident)
    }
}
```

## Ownership of bytes

Decoding never copies. A decoded message's `Body`, and every `[]byte` it leads to, alias
the buffer the frame was read into and stay valid until the next read on that connection.
Copy what you need to keep; `Message.Clone` does it for a whole message. Encoding is the
mirror: every `Append*` writes into a slice you own and allocates only to grow.

That is what makes a steady fleet free. One `Location` per session, reused, decodes a
camera's whole lifetime without allocating:

```
BenchmarkLocationDecode-10      17.8 ns/op    0 B/op   0 allocs/op   position with three additions
BenchmarkLocationEncode-10      10.2 ns/op    0 B/op   0 allocs/op
BenchmarkBatchDecode-10          591 ns/op    0 B/op   0 allocs/op   0x0704, fifty positions
BenchmarkFrameRoundTrip-10      98.6 ns/op    0 B/op   0 allocs/op   encode, escape, unescape, decode
BenchmarkAlarmDecode-10         25.7 ns/op    0 B/op   0 allocs/op   T/JSATL12 DMS extension
BenchmarkAlarmEncode-10         11.3 ns/op    0 B/op   0 allocs/op
BenchmarkAlarmNumber-10         12.4 ns/op    0 B/op   0 allocs/op   0000001-20260919203015-07
BenchmarkPhone-10               15.9 ns/op   16 B/op   1 allocs/op   the one allocation, see below
BenchmarkParse-10               7.5 ns/op     0 B/op   0 allocs/op   one JT/T 1078 media packet
BenchmarkJoinFragmented-10     59.5 ns/op     0 B/op   0 allocs/op   a frame out of three packets
```

`go test -bench . -benchmem -count 3 ./...` on an Apple M4, Go 1.27.0, middle run. Take the
ratios, not the absolute numbers. `Phone` allocates because it returns a `string`; a session
calls it once at registration and compares raw BCD forever after. The media channel is
the same rule under more pressure — a camera sends a hundred packets a second, so
`Packet.SIM` stays six raw BCD bytes and `Camera()` is called once per connection. A
frame handed to `OnFrame` aliases either the read buffer or the joiner's own: write it
or copy it before the callback returns.

## Correctness

Unit tests build every message to the letter of the standard and read it back, and where
a capture of a real device exists it is replayed instead: the attachment upload in
`attach/attach_test.go` is one a camera really sent, packets arriving at offsets 4, 8 and
0 for a file that has to come out as `helloword123`.

The media channel is held to the same bar: `conformance/stream_test.go` encodes all five
JT/T 1078 header shapes with both libraries and compares the bytes, reads each one's
output with the other, and runs the reference's own capture vectors — including two
packets in one buffer, which is what a read off a socket actually looks like.

Beyond that, `conformance/` is a module of its own that checks this library against
[cuteLittleDevil/go-jt808](https://github.com/cuteLittleDevil/go-jt808), the MIT
implementation that has been run against real hardware for years. It encodes every
message with both and compares the bytes, decodes each one's output with the other, and
runs both servers against the other's terminal over a real socket. It is separate so that
this library keeps no dependencies, and it needs the reference in the module cache:

```bash
cd conformance && go test ./...
```

One difference is on the record there: the reference slices the shared tail of a `0x70`
harsh-driving extension one byte past its end, which panics when the extension is the
last thing in a report. The standard puts the tail where this library reads it.

## Versions

The 2011, 2013 and 2019 editions differ in the header — 2019 carries a version byte and a
ten-byte terminal number where the older ones carry six — and in a few bodies.
A decoded header remembers which it was, and a reply goes back in the dialect the device
speaks, so a mixed fleet needs no configuration.

## Getting the video into your own software

Two routes. Run your own server on this package: it accepts the camera's connection,
answers registration and authentication, and hands your code locations, alarms and whole
H.264 frames; storage, transcoding and playback stay with you. Or point the cameras at a
hosted gateway and read events, clips and vehicles over an HTTP API with alert webhooks.
FleetSight's gateway is built on this package (in early access, $3 a camera a month).
Both routes, with the endpoints and webhook events, are laid out at
https://fleetsight.app/developers/.

A third route: run the whole platform yourself.
[fleetsight](https://github.com/assettrackhq/fleetsight) terminates JT/T 808, JT/T 1078 and
T/JSATL12 on one VM with Postgres and a web console with live video, alarm clips and trips,
AGPL-3.0.

## Licence

Apache-2.0.
