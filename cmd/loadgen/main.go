// ABOUTME: N cameras on real sockets at once, to answer how many one gateway holds.
// ABOUTME: Run it before believing any number about how many cameras a server holds.
package main

import (
	"flag"
	"log"
	"math/rand/v2"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/jsatl"
	"github.com/assettrackhq/jt808/terminal"
)

var (
	dialed, failed, sent, werr atomic.Int64
)

func main() {
	n := flag.Int("n", 1000, "cameras")
	addr := flag.String("addr", "127.0.0.1:18808", "gateway")
	every := flag.Duration("every", 5*time.Second, "position interval")
	ramp := flag.Duration("ramp", 20*time.Second, "time to connect them all")
	dur := flag.Duration("dur", 60*time.Second, "steady state after the ramp")
	alarmEvery := flag.Int("alarm-every", 0, "every Nth position carries a T/JSATL12 alarm, 0 for none")
	src := flag.String("src", "", "comma separated local addresses to dial from, for more ephemeral ports")
	flag.Parse()

	stop := make(chan struct{})
	var wg sync.WaitGroup
	gap := *ramp / time.Duration(*n)
	for i := 0; i < *n; i++ {
		wg.Add(1)
		go camera(&wg, i, *addr, *every, *alarmEvery, sources(*src), stop)
		time.Sleep(gap)
	}
	log.Printf("ramp done: dialed=%d failed=%d", dialed.Load(), failed.Load())
	start, base := time.Now(), sent.Load()
	time.Sleep(*dur)
	d := time.Since(start).Seconds()
	log.Printf("steady: cameras=%d msgs=%d rate=%.0f/s writeErrors=%d failed=%d",
		dialed.Load()-failed.Load(), sent.Load()-base, float64(sent.Load()-base)/d, werr.Load(), failed.Load())
	close(stop)
	wg.Wait()
}

func camera(wg *sync.WaitGroup, i int, addr string, every time.Duration, alarmEvery int, src []string, stop <-chan struct{}) {
	defer wg.Done()
	ident := ident15(i)
	c, err := dial(addr, ident, src, i)
	dialed.Add(1)
	if err != nil {
		failed.Add(1)
		return
	}
	defer c.Close()

	code, err := c.Register(jt808.Register{Manufacturer: "BSJ", Model: "JC400", Plate: []byte("TEST")}, 10*time.Second)
	if err != nil {
		failed.Add(1)
		return
	}
	if err := c.Auth(code); err != nil {
		failed.Add(1)
		return
	}

	// The platform answers every report; nobody reads it, the socket fills, the
	// server blocks on write. So the camera drains its side like a real one does.
	go func() {
		for {
			if _, err := c.Read(); err != nil {
				return
			}
		}
	}()

	loc := jt808.Location{
		Status: 0b11, Lat: 59329300, Lon: 18068600, Altitude: 120, Speed: 620, Heading: 90,
		Additions: []jt808.Addition{
			{ID: jt808.AddMileage, Data: []byte{0x00, 0x12, 0xd6, 0x87}},
			{ID: jt808.AddRSSI, Data: []byte{0x1f}},
			{ID: jt808.AddSatellites, Data: []byte{0x0b}},
		},
	}
	alarm := jsatl.Alarm{
		Ext: jsatl.ExtDMS, ID: 42, Flag: jsatl.FlagStart, Type: jsatl.DMSFatigue,
		Level: jsatl.LevelSevere, Fatigue: 7, Speed: 62, Altitude: 120,
		Lat: 59329300, Lon: 18068600, Status: 0b11,
	}
	body := make([]byte, 0, 256)

	// Spread the reports so a thousand cameras do not all speak on the same tick.
	time.Sleep(time.Duration(rand.Int64N(int64(every))))
	t := time.NewTicker(every)
	defer t.Stop()
	for count := 0; ; count++ {
		select {
		case <-stop:
			return
		case now := <-t.C:
			loc.Time = clock(now)
			loc.Additions = loc.Additions[:3]
			if alarmEvery > 0 && count%alarmEvery == 0 {
				alarm.Time, alarm.Sign.Time = loc.Time, loc.Time
				alarm.Sign.Serial = uint8(count%99) + 1
				copy(alarm.Sign.Terminal[:], ident[8:])
				loc.Additions = append(loc.Additions, jt808.Addition{
					ID: jsatl.ExtDMS, Data: alarm.AppendData(nil),
				})
			}
			body = loc.AppendBody(body[:0])
			if _, err := c.Send(jt808.MsgLocation, body); err != nil {
				werr.Add(1)
				return
			}
			sent.Add(1)
		}
	}
}

// dial spreads the clients over several local addresses: one address runs out of
// ephemeral ports at about sixteen thousand sockets, and that is the load generator's
// limit, not the server's.
func dial(addr, ident string, src []string, i int) (*terminal.Client, error) {
	if len(src) == 0 {
		return terminal.Dial(addr, ident, jt808.V2019)
	}
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(src[i%len(src)])}}
	conn, err := d.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	return terminal.New(conn, ident, jt808.V2019), nil
}

func sources(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func clock(t time.Time) jt808.Time {
	t = t.UTC().Add(8 * time.Hour)
	return jt808.Time{
		Year: uint8(t.Year() % 100), Month: uint8(t.Month()), Day: uint8(t.Day()),
		Hour: uint8(t.Hour()), Minute: uint8(t.Minute()), Second: uint8(t.Second()),
	}
}

func ident15(i int) string {
	b := []byte("869951000000000")
	for p := len(b) - 1; i > 0; p-- {
		b[p] = byte('0' + i%10)
		i /= 10
	}
	return string(b)
}
