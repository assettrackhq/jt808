// ABOUTME: What a dispatch platform sends a bus: departure orders, rosters and their
// ABOUTME: changes, replies to the driver's requests, firmware notices, passenger information.

package streamax

import (
	"encoding/binary"

	"github.com/assettrackhq/jt808"
)

// Trip is one run on the roster: the route and sign the bus shows, who is working it, when
// it leaves and where it goes. It is the unit a departure order, a roster and a plan change
// are all built from.
type Trip struct {
	Route      uint32
	Board      string // 路牌, the route board in the window
	Run        string // 车次, which run of the day this is
	VehicleNo  string // 自编号, the operator's own number for the bus
	Traffic    uint8  // one of the Traffic values
	Dispatch   uint8  // one of the Dispatch values
	DriverID   string
	DriverName string
	Attendant1 string
	Attendant2 string
	Start      jt808.Time
	End        jt808.Time
	FromID     uint32
	From       string // 起点站, where the run starts
	ToID       uint32
	To         string // 终点站, where it ends
}

func readTrip(r *reader) Trip {
	var t Trip
	t.Route = r.u32()
	t.Board = r.z()
	t.Run = r.z()
	t.VehicleNo = r.z()
	t.Traffic = r.u8()
	t.Dispatch = r.u8()
	t.DriverID = r.z()
	t.DriverName = r.z()
	t.Attendant1 = r.z()
	t.Attendant2 = r.z()
	t.Start = r.time()
	t.End = r.time()
	t.FromID = r.u32()
	t.From = r.z()
	t.ToID = r.u32()
	t.To = r.z()
	return t
}

func appendTrip(dst []byte, t Trip) []byte {
	dst = binary.BigEndian.AppendUint32(dst, t.Route)
	dst = appendZ(dst, t.Board)
	dst = appendZ(dst, t.Run)
	dst = appendZ(dst, t.VehicleNo)
	dst = append(dst, t.Traffic, t.Dispatch)
	dst = appendZ(dst, t.DriverID)
	dst = appendZ(dst, t.DriverName)
	dst = appendZ(dst, t.Attendant1)
	dst = appendZ(dst, t.Attendant2)
	dst = t.Start.AppendBCD(dst)
	dst = t.End.AppendBCD(dst)
	dst = binary.BigEndian.AppendUint32(dst, t.FromID)
	dst = appendZ(dst, t.From)
	dst = binary.BigEndian.AppendUint32(dst, t.ToID)
	return appendZ(dst, t.To)
}

// readTrips reads a one-byte count and that many trips.
func readTrips(r *reader) []Trip {
	n := int(r.u8())
	if n == 0 {
		return nil
	}
	ts := make([]Trip, n)
	for i := range ts {
		ts[i] = readTrip(r)
	}
	return ts
}

func appendTrips(dst []byte, ts []Trip) []byte {
	dst = append(dst, uint8(len(ts)))
	for _, t := range ts {
		dst = appendTrip(dst, t)
	}
	return dst
}

// Info is one line for the passenger signs: what to show, until when, where on the screen
// and how insistently.
type Info struct {
	No       uint8
	Content  string // GBK, as it arrived
	Expires  jt808.Time
	Priority uint8  // one of the Info priorities
	Show     uint8  // one of the Show values
	Position uint16 // where on the sign it goes
}

func readInfo(r *reader) []Info {
	n := int(r.u8())
	if n == 0 {
		return nil
	}
	is := make([]Info, n)
	for i := range is {
		is[i] = Info{
			No:       r.u8(),
			Content:  r.z(),
			Expires:  r.time(),
			Priority: r.u8(),
			Show:     r.u8(),
			Position: r.u16(),
		}
	}
	return is
}

func appendInfo(dst []byte, is []Info) []byte {
	dst = append(dst, uint8(len(is)))
	for _, i := range is {
		dst = append(dst, i.No)
		dst = appendZ(dst, i.Content)
		dst = i.Expires.AppendBCD(dst)
		dst = append(dst, i.Priority, i.Show)
		dst = binary.BigEndian.AppendUint16(dst, i.Position)
	}
	return dst
}

// Departure orders the bus out on a run: 0x8B01, 发车通知.
type Departure struct {
	Trip Trip
	// Additional is what the dispatcher has to say to the driver, as it was sent. Firmware
	// in the field puts a sentence and a brace-delimited parameter list here.
	Additional string
	Time       jt808.Time
}

// Decode reads the body of a 0x8B01.
func (d *Departure) Decode(body []byte) error {
	r := reader{b: body}
	d.Trip = readTrip(&r)
	d.Additional = r.z()
	d.Time = r.time()
	return r.err()
}

// AppendBody writes the body of a 0x8B01.
func (d Departure) AppendBody(dst []byte) []byte {
	dst = appendTrip(dst, d.Trip)
	dst = appendZ(dst, d.Additional)
	return d.Time.AppendBCD(dst)
}

// ServiceChange moves the bus onto other business mid-shift — into the depot, to a
// fuelling point, out of service: 0x8B02, 业务变更指令.
type ServiceChange struct {
	Route      uint32
	Traffic    uint8 // one of the Traffic values
	Additional string
}

// Decode reads the body of a 0x8B02.
func (c *ServiceChange) Decode(body []byte) error {
	r := reader{b: body}
	c.Route = r.u32()
	c.Traffic = r.u8()
	c.Additional = r.z()
	return r.err()
}

// AppendBody writes the body of a 0x8B02.
func (c ServiceChange) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, c.Route)
	dst = append(dst, c.Traffic)
	return appendZ(dst, c.Additional)
}

// PlanChange adds runs to the roster, adjusts them or takes them off: 0x8B03,
// 行车计划变更通知.
type PlanChange struct {
	Kind  uint8 // one of the Plan values
	Trips []Trip
}

// Decode reads the body of a 0x8B03.
func (c *PlanChange) Decode(body []byte) error {
	r := reader{b: body}
	c.Kind = r.u8()
	c.Trips = readTrips(&r)
	return r.err()
}

// AppendBody writes the body of a 0x8B03. The count is one byte, so it carries at most 255
// trips.
func (c PlanChange) AppendBody(dst []byte) []byte {
	return appendTrips(append(dst, c.Kind), c.Trips)
}

// AttendanceReply tells the terminal whether a sign-on was accepted: 0x8B05, 考勤应答.
type AttendanceReply struct {
	Response   uint8
	Time       jt808.Time
	Additional string
}

// Decode reads the body of a 0x8B05.
func (a *AttendanceReply) Decode(body []byte) error {
	r := reader{b: body}
	a.Response = r.u8()
	a.Time = r.time()
	a.Additional = r.rest()
	return r.err()
}

// AppendBody writes the body of a 0x8B05.
func (a AttendanceReply) AppendBody(dst []byte) []byte {
	dst = append(dst, a.Response)
	dst = a.Time.AppendBCD(dst)
	return appendZ(dst, a.Additional)
}

// TimeReply answers TimeRequest with the platform's own clock: 0x8B06, 校时应答.
type TimeReply struct {
	Time jt808.Time
}

// Decode reads the body of a 0x8B06.
func (t *TimeReply) Decode(body []byte) error {
	r := reader{b: body}
	t.Time = r.time()
	return r.err()
}

// AppendBody writes the body of a 0x8B06.
func (t TimeReply) AppendBody(dst []byte) []byte { return t.Time.AppendBCD(dst) }

// Plan is a day's roster: the runs the bus is to work, between the hours the plan covers.
// 0x8B07, 行车计划下发.
type Plan struct {
	Day   Date
	Start jt808.Time
	End   jt808.Time
	Trips []Trip
	// Additional is optional here, unlike elsewhere: a plan that ends with its last trip
	// carries none, and one is written only when it is set.
	Additional string
}

// Decode reads the body of a 0x8B07.
func (p *Plan) Decode(body []byte) error {
	r := reader{b: body}
	p.Day = r.date()
	p.Start = r.time()
	p.End = r.time()
	p.Trips = readTrips(&r)
	p.Additional = ""
	if r.left() > 0 {
		p.Additional = r.z()
	}
	return r.err()
}

// AppendBody writes the body of a 0x8B07. The count is one byte, so it carries at most 255
// trips.
func (p Plan) AppendBody(dst []byte) []byte {
	dst = p.Day.AppendBCD(dst)
	dst = p.Start.AppendBCD(dst)
	dst = p.End.AppendBCD(dst)
	dst = appendTrips(dst, p.Trips)
	if p.Additional == "" {
		return dst
	}
	return appendZ(dst, p.Additional)
}

// ServiceReply answers ServiceRequest, and hands the bus the run it is to work next:
// 0x8B09, 业务请求应答.
type ServiceReply struct {
	Serial     uint16 // the serial of the request being answered
	Response   uint8
	Time       jt808.Time
	Trip       Trip
	Additional string
}

// Decode reads the body of a 0x8B09.
func (s *ServiceReply) Decode(body []byte) error {
	r := reader{b: body}
	s.Serial = r.u16()
	s.Response = r.u8()
	s.Time = r.time()
	s.Trip = readTrip(&r)
	s.Additional = r.z()
	return r.err()
}

// AppendBody writes the body of a 0x8B09.
func (s ServiceReply) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, s.Serial)
	dst = append(dst, s.Response)
	dst = s.Time.AppendBCD(dst)
	dst = appendTrip(dst, s.Trip)
	return appendZ(dst, s.Additional)
}

// UpdateNotice sends the terminal to fetch new firmware over FTP: 0x8B0A, 升级通知.
// UpdateResult says how it went.
type UpdateNotice struct {
	Host     string
	Port     uint16
	User     string
	Password string
}

// Decode reads the body of a 0x8B0A.
func (u *UpdateNotice) Decode(body []byte) error {
	r := reader{b: body}
	u.Host = r.z()
	u.Port = r.u16()
	u.User = r.z()
	u.Password = r.z()
	return r.err()
}

// AppendBody writes the body of a 0x8B0A.
func (u UpdateNotice) AppendBody(dst []byte) []byte {
	dst = appendZ(dst, u.Host)
	dst = binary.BigEndian.AppendUint16(dst, u.Port)
	dst = appendZ(dst, u.User)
	return appendZ(dst, u.Password)
}

// InfoPost gives the signs something to show: 0x8B0C, 乘客信息发布.
type InfoPost struct {
	Kind  uint8 // InfoPreset or InfoInstant
	Items []Info
}

// Decode reads the body of a 0x8B0C.
func (p *InfoPost) Decode(body []byte) error {
	r := reader{b: body}
	p.Kind = r.u8()
	p.Items = readInfo(&r)
	return r.err()
}

// AppendBody writes the body of a 0x8B0C. The count is one byte, so it carries at most 255
// items.
func (p InfoPost) AppendBody(dst []byte) []byte {
	return appendInfo(append(dst, p.Kind), p.Items)
}

// InfoQuery asks what the signs are showing: 0x8B0D, 乘客信息查询. InfoReply answers it.
type InfoQuery struct {
	Kind uint8 // InfoPreset or InfoInstant
}

// Decode reads the body of a 0x8B0D.
func (q *InfoQuery) Decode(body []byte) error {
	r := reader{b: body}
	q.Kind = r.u8()
	return r.err()
}

// AppendBody writes the body of a 0x8B0D.
func (q InfoQuery) AppendBody(dst []byte) []byte { return append(dst, q.Kind) }
