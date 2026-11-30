// ABOUTME: A camera that does not exist yet: registers, drives a loop around a city and raises alarms.
// ABOUTME: It is how a platform built on this library is demonstrated and load-checked without hardware.
package main

import (
	"flag"
	"log"
	"math"
	"net"
	"time"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/terminal"
)

// What the live half needs and the flags do not carry into the callbacks.
var (
	ffmpegPath *string
	liveFPS    *int
	sim        string
	dialer     net.Dialer
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8808", "gateway address")
	ident := flag.String("ident", "869951030000001", "terminal id")
	every := flag.Duration("every", 5*time.Second, "position interval")
	alarmEvery := flag.Int("alarm-every", 4, "raise an alarm every N positions, 0 to stay quiet")
	ffmpeg := flag.String("ffmpeg", "ffmpeg", "ffmpeg binary that generates the live picture")
	fps := flag.Int("fps", 15, "live frame rate")
	lat := flag.Float64("lat", 59.3293, "start latitude")
	lon := flag.Float64("lon", 18.0686, "start longitude")
	flag.Parse()
	ffmpegPath, liveFPS = ffmpeg, fps
	// Six BCD bytes is what a media packet has for the camera's number: the tail of
	// the ident, which is what the gateway matches on.
	sim = *ident
	if len(sim) > 12 {
		sim = sim[len(sim)-12:]
	}

	device, err := terminal.Dial(*addr, *ident, jt808.V2019)
	if err != nil {
		log.Fatalf("dial %s: %v", *addr, err)
	}
	defer device.Close()

	code, err := device.Register(jt808.Register{
		Manufacturer: "BSJ", Model: "JC400", TerminalID: *ident, PlateColour: 1,
	}, 5*time.Second)
	if err != nil {
		log.Fatalf("register: %v", err)
	}
	if err := device.Auth(code); err != nil {
		log.Fatalf("authenticate: %v", err)
	}
	go func() {
		if err := device.Serve(answer); err != nil {
			log.Fatalf("connection closed: %v", err)
		}
	}()
	log.Printf("camera %s online at %s", *ident, *addr)

	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()
	tick := time.NewTicker(*every)
	defer tick.Stop()

	var n int
	serial := uint8(1)
	for {
		select {
		case <-heartbeat.C:
			if err := device.Heartbeat(); err != nil {
				log.Fatalf("heartbeat: %v", err)
			}
		case <-tick.C:
			n++
			// A slow circle, so the track on the map is a track and not a dot.
			angle := float64(n) / 12 * math.Pi
			la := *lat + 0.01*math.Sin(angle)
			lo := *lon + 0.02*math.Cos(angle)

			var alarm *jt808.Addition
			if *alarmEvery > 0 && n%*alarmEvery == 0 {
				alarm = jsatlAlarm(serial)
				serial++
				log.Printf("alarm 0x%02x type %d", alarm.ID, alarm.Data[5])
			}
			if _, err := device.Send(jt808.MsgLocation, report(la, lo, alarm, *every)); err != nil {
				log.Fatalf("report: %v", err)
			}
			log.Printf("position %d: %.5f %.5f", n, la, lo)
		}
	}
}
