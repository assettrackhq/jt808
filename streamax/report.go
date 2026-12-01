// ABOUTME: What a bus terminal reports to the dispatch platform: stops, passenger counts,
// ABOUTME: violations, attendance, requests, update results and device faults.

package streamax

import (
	"encoding/binary"

	"github.com/assettrackhq/jt808"
)

// Signon registers the bus as working a route, with the driver who signed on for it:
// 0x0B01, 运营登记.
type Signon struct {
	Route  uint32
	Worker string
}

// Decode reads the body of a 0x0B01.
func (s *Signon) Decode(body []byte) error {
	r := reader{b: body}
	s.Route = r.u32()
	s.Worker = r.rest()
	return r.err()
}

// AppendBody writes the body of a 0x0B01.
func (s Signon) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, s.Route)
	return appendZ(dst, s.Worker)
}

// Door is one door's tally since the last report: who boarded through it and who got off.
type Door struct {
	No  uint8
	On  uint8
	Off uint8
}

// StationEvent is an arrival, a departure, or a passenger count taken at a stop: 0x0B02,
// 到离站信息上报. Kind says which.
type StationEvent struct {
	Route     uint32
	Kind      uint8 // one of the Stop values
	Traffic   uint8 // one of the Traffic values
	StationID uint32
	StationNo uint8 // where the stop sits in the route's own numbering
	Tag       uint8
	Latitude  uint32
	Longitude uint32
	Altitude  uint16
	Speed     uint16 // 0.1 km/h
	Direction uint16 // degrees clockwise from north
	Time      jt808.Time
	Persons   uint16 // what the counter says is aboard
	// DoorCount is the number of doors the device claims to report. It is written back as
	// given rather than counted from Doors, because a device can send a count its own body
	// cannot hold — the one published capture of this message declares 46 doors in seven
	// remaining bytes — and such a frame should survive a decode and an encode unchanged.
	DoorCount uint8
	// Doors is filled only when the body is long enough for the count the device sent.
	Doors []Door
	// Tail is whatever the fields above did not claim.
	Tail []byte
}

// Decode reads the body of a 0x0B02.
func (e *StationEvent) Decode(body []byte) error {
	r := reader{b: body}
	e.Route = r.u32()
	e.Kind = r.u8()
	e.Traffic = r.u8()
	e.StationID = r.u32()
	e.StationNo = r.u8()
	e.Tag = r.u8()
	e.Latitude = r.u32()
	e.Longitude = r.u32()
	e.Altitude = r.u16()
	e.Speed = r.u16()
	e.Direction = r.u16()
	e.Time = r.time()
	e.Persons = r.u16()
	e.DoorCount = r.u8()
	e.Doors = nil
	if n := int(e.DoorCount); n > 0 && r.left() >= n*3 {
		e.Doors = make([]Door, n)
		for i := range e.Doors {
			e.Doors[i] = Door{No: r.u8(), On: r.u8(), Off: r.u8()}
		}
	}
	e.Tail = r.tail()
	return r.err()
}

// AppendBody writes the body of a 0x0B02.
func (e StationEvent) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, e.Route)
	dst = append(dst, e.Kind, e.Traffic)
	dst = binary.BigEndian.AppendUint32(dst, e.StationID)
	dst = append(dst, e.StationNo, e.Tag)
	dst = binary.BigEndian.AppendUint32(dst, e.Latitude)
	dst = binary.BigEndian.AppendUint32(dst, e.Longitude)
	dst = binary.BigEndian.AppendUint16(dst, e.Altitude)
	dst = binary.BigEndian.AppendUint16(dst, e.Speed)
	dst = binary.BigEndian.AppendUint16(dst, e.Direction)
	dst = e.Time.AppendBCD(dst)
	dst = binary.BigEndian.AppendUint16(dst, e.Persons)
	dst = append(dst, e.DoorCount)
	for _, d := range e.Doors {
		dst = append(dst, d.No, d.On, d.Off)
	}
	return append(dst, e.Tail...)
}

// PointEvent is a bus entering or leaving a place the operator cares about — a terminus, a
// depot, a fuelling point, an accident black spot: 0x0B03, 进出定点信息上报.
type PointEvent struct {
	Route     uint32
	Entering  uint8 // 1 entering, 2 leaving, as the Stop values read here
	Traffic   uint8
	StationID uint32
	Tag       uint8
	Latitude  uint32
	Longitude uint32
	Altitude  uint16
	Speed     uint16
	Direction uint16
	Time      jt808.Time
	Site      uint8 // one of the Site values
	// Tail is whatever is left. The one published capture of this message carries four
	// bytes past the last named field, and they are kept rather than guessed at.
	Tail []byte
}

// Decode reads the body of a 0x0B03.
func (e *PointEvent) Decode(body []byte) error {
	r := reader{b: body}
	e.Route = r.u32()
	e.Entering = r.u8()
	e.Traffic = r.u8()
	e.StationID = r.u32()
	e.Tag = r.u8()
	e.Latitude = r.u32()
	e.Longitude = r.u32()
	e.Altitude = r.u16()
	e.Speed = r.u16()
	e.Direction = r.u16()
	e.Time = r.time()
	e.Site = r.u8()
	e.Tail = r.tail()
	return r.err()
}

// AppendBody writes the body of a 0x0B03.
func (e PointEvent) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, e.Route)
	dst = append(dst, e.Entering, e.Traffic)
	dst = binary.BigEndian.AppendUint32(dst, e.StationID)
	dst = append(dst, e.Tag)
	dst = binary.BigEndian.AppendUint32(dst, e.Latitude)
	dst = binary.BigEndian.AppendUint32(dst, e.Longitude)
	dst = binary.BigEndian.AppendUint16(dst, e.Altitude)
	dst = binary.BigEndian.AppendUint16(dst, e.Speed)
	dst = binary.BigEndian.AppendUint16(dst, e.Direction)
	dst = e.Time.AppendBCD(dst)
	dst = append(dst, e.Site)
	return append(dst, e.Tail...)
}

// Violation is the terminal's own judgement that the bus is being driven badly, or the
// driving conditions a platform asked for: 0x0B04, 违规信息上报.
type Violation struct {
	Route uint32
	Kind  uint8 // one of the Violation values
	// Value is what was measured, and Standard what it should have been — a speed in
	// 0.1 km/h, a temperature, a dwell in seconds, depending on Kind. Which of the two the
	// message carries depends on Kind alone; Carries says which.
	Value     uint16
	Standard  uint16
	Latitude  uint32
	Longitude uint32
	Altitude  uint16
	Speed     uint16
	Direction uint16
	Time      jt808.Time
	Reissue   uint8 // set when the terminal is sending this again from its own store
	// Additional is whatever the terminal has to add, as it sent it. Firmware in the field
	// puts JSON here.
	Additional string
}

// Carries says which of Value and Standard a violation of this kind sends. The status
// report, 0x0C, is the one kind with a value and nothing to measure it against, and the
// off-route alarm, 0x0B, sends neither.
func Carries(kind uint8) (value, standard bool) {
	switch {
	case kind >= ViolationSpeeding && kind <= ViolationOverloaded, kind == ViolationOverLimit:
		return true, true
	case kind == ViolationStatus:
		return true, false
	}
	return false, false
}

// Decode reads the body of a 0x0B04.
func (v *Violation) Decode(body []byte) error {
	r := reader{b: body}
	v.Route = r.u32()
	v.Kind = r.u8()
	v.Value, v.Standard = 0, 0
	value, standard := Carries(v.Kind)
	if value {
		v.Value = r.u16()
	}
	if standard {
		v.Standard = r.u16()
	}
	v.Latitude = r.u32()
	v.Longitude = r.u32()
	v.Altitude = r.u16()
	v.Speed = r.u16()
	v.Direction = r.u16()
	v.Time = r.time()
	v.Reissue = r.u8()
	v.Additional = r.rest()
	return r.err()
}

// AppendBody writes the body of a 0x0B04.
func (v Violation) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, v.Route)
	dst = append(dst, v.Kind)
	if value, standard := Carries(v.Kind); value {
		dst = binary.BigEndian.AppendUint16(dst, v.Value)
		if standard {
			dst = binary.BigEndian.AppendUint16(dst, v.Standard)
		}
	}
	dst = binary.BigEndian.AppendUint32(dst, v.Latitude)
	dst = binary.BigEndian.AppendUint32(dst, v.Longitude)
	dst = binary.BigEndian.AppendUint16(dst, v.Altitude)
	dst = binary.BigEndian.AppendUint16(dst, v.Speed)
	dst = binary.BigEndian.AppendUint16(dst, v.Direction)
	dst = v.Time.AppendBCD(dst)
	dst = append(dst, v.Reissue)
	return appendZ(dst, v.Additional)
}

// Attendance is a driver or conductor starting a shift, ending one, or simply checking in:
// 0x0B05, 考勤.
type Attendance struct {
	Route  uint32
	Worker string
	Time   jt808.Time
	Kind   uint8 // one of the Attend values
	How    uint8 // AttendByCard or AttendByNumber
}

// Decode reads the body of a 0x0B05.
func (a *Attendance) Decode(body []byte) error {
	r := reader{b: body}
	a.Route = r.u32()
	a.Worker = r.cut(8)
	a.Time = r.time()
	a.Kind = r.u8()
	a.How = r.u8()
	return r.err()
}

// AppendBody writes the body of a 0x0B05.
func (a Attendance) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, a.Route)
	dst = appendZ(dst, a.Worker)
	dst = a.Time.AppendBCD(dst)
	return append(dst, a.Kind, a.How)
}

// TimeRequest asks the platform for the time, and says what the terminal thinks it is:
// 0x0B06, 校时请求. TimeReply answers it.
type TimeRequest struct {
	Time jt808.Time
}

// Decode reads the body of a 0x0B06.
func (t *TimeRequest) Decode(body []byte) error {
	r := reader{b: body}
	t.Time = r.time()
	return r.err()
}

// AppendBody writes the body of a 0x0B06.
func (t TimeRequest) AppendBody(dst []byte) []byte { return t.Time.AppendBCD(dst) }

// PlanRequest asks for a driver's roster for a day: 0x0B07, 行车计划请求. Plan answers it.
type PlanRequest struct {
	Day    Date
	Worker string
}

// Decode reads the body of a 0x0B07.
func (p *PlanRequest) Decode(body []byte) error {
	r := reader{b: body}
	p.Day = r.date()
	p.Worker = r.rest()
	return r.err()
}

// AppendBody writes the body of a 0x0B07.
func (p PlanRequest) AppendBody(dst []byte) []byte {
	return appendZ(p.Day.AppendBCD(dst), p.Worker)
}

// Registration records the bus leaving on a run or returning to the depot: 0x0B08,
// 业务登记.
type Registration struct {
	Route  uint32
	Worker string
	Kind   uint8 // RegisterDeparture or RegisterDepot
	Time   jt808.Time
}

// Decode reads the body of a 0x0B08.
func (g *Registration) Decode(body []byte) error {
	r := reader{b: body}
	g.Route = r.u32()
	g.Worker = r.cut(7)
	g.Kind = r.u8()
	g.Time = r.time()
	return r.err()
}

// AppendBody writes the body of a 0x0B08.
func (g Registration) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, g.Route)
	dst = appendZ(dst, g.Worker)
	dst = append(dst, g.Kind)
	return g.Time.AppendBCD(dst)
}

// ServiceRequest is the driver asking the dispatcher for something — a roster, a handover,
// fuel, a repair, the end of the task: 0x0B09, 业务请求. ServiceReply answers it.
type ServiceRequest struct {
	Route  uint32
	Worker string
	Code   uint8 // one of the Request values
	Time   jt808.Time
}

// Decode reads the body of a 0x0B09.
func (s *ServiceRequest) Decode(body []byte) error {
	r := reader{b: body}
	s.Route = r.u32()
	s.Worker = r.cut(7)
	s.Code = r.u8()
	s.Time = r.time()
	return r.err()
}

// AppendBody writes the body of a 0x0B09.
func (s ServiceRequest) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, s.Route)
	dst = appendZ(dst, s.Worker)
	dst = append(dst, s.Code)
	return s.Time.AppendBCD(dst)
}

// UpdateResult says how a firmware update went: 0x0B0A, 升级结果上报. UpdateNotice starts one.
type UpdateResult struct {
	Route uint32
	Code  uint8 // one of the Update values
	Time  jt808.Time
	File  string
}

// Decode reads the body of a 0x0B0A.
func (u *UpdateResult) Decode(body []byte) error {
	r := reader{b: body}
	u.Route = r.u32()
	u.Code = r.u8()
	u.Time = r.time()
	u.File = r.rest()
	return r.err()
}

// AppendBody writes the body of a 0x0B0A.
func (u UpdateResult) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, u.Route)
	dst = append(dst, u.Code)
	dst = u.Time.AppendBCD(dst)
	return appendZ(dst, u.File)
}

// DeviceFault reports a piece of the bus's equipment misbehaving — a sign, a farebox, the
// passenger counter: 0x0B0B, 设备故障上报.
type DeviceFault struct {
	Device  uint8 // one of the Device values
	Address uint8 // one of the Address values
	Version string
	Fault   uint8 // one of the Fault values
	Time    jt808.Time
}

// Decode reads the body of a 0x0B0B.
func (d *DeviceFault) Decode(body []byte) error {
	r := reader{b: body}
	d.Device = r.u8()
	d.Address = r.u8()
	d.Version = r.cut(7)
	d.Fault = r.u8()
	d.Time = r.time()
	return r.err()
}

// AppendBody writes the body of a 0x0B0B.
func (d DeviceFault) AppendBody(dst []byte) []byte {
	dst = append(dst, d.Device, d.Address)
	dst = appendZ(dst, d.Version)
	dst = append(dst, d.Fault)
	return d.Time.AppendBCD(dst)
}

// InfoReply answers a query for what the signs are currently showing: 0x0B0D,
// 乘客信息查询应答.
type InfoReply struct {
	Kind  uint8 // InfoPreset or InfoInstant
	Items []Info
}

// Decode reads the body of a 0x0B0D.
func (p *InfoReply) Decode(body []byte) error {
	r := reader{b: body}
	p.Kind = r.u8()
	p.Items = readInfo(&r)
	return r.err()
}

// AppendBody writes the body of a 0x0B0D. The count is one byte, so it carries at most 255
// items.
func (p InfoReply) AppendBody(dst []byte) []byte {
	return appendInfo(append(dst, p.Kind), p.Items)
}
