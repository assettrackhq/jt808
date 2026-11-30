// ABOUTME: The commands that act on the device rather than on its video: settings, control, text, photos, PTZ.
// ABOUTME: These are what a vendor platform does out of the box, so a platform without them reads as unfinished.
package jt808

import "encoding/binary"

// Param is one terminal setting: an id from table 10 of the standard and its bytes.
// The width is the id's, not ours, so the value is carried raw and the helpers below
// write the three widths the table actually uses.
type Param struct {
	ID    uint32
	Value []byte
}

// ByteParam, WordParam, DWordParam and StringParam build a Param of each width the
// standard defines. A setting sent at the wrong width is rejected by the terminal.
func ByteParam(id uint32, v uint8) Param { return Param{ID: id, Value: []byte{v}} }
func WordParam(id uint32, v uint16) Param {
	return Param{ID: id, Value: binary.BigEndian.AppendUint16(nil, v)}
}
func DWordParam(id uint32, v uint32) Param {
	return Param{ID: id, Value: binary.BigEndian.AppendUint32(nil, v)}
}
func StringParam(id uint32, v string) Param {
	return Param{ID: id, Value: []byte(v)}
}

// The parameter ids a platform sets in practice. The rest of table 10 travels by id:
// this package refuses to become a catalogue of every vendor's extensions.
const (
	ParamHeartbeat   uint32 = 0x0001 // seconds
	ParamTCPTimeout  uint32 = 0x0002 // seconds
	ParamTCPRetries  uint32 = 0x0003
	ParamMainServer  uint32 = 0x0013 // host or IP
	ParamBackup      uint32 = 0x0017
	ParamReportWhile uint32 = 0x0029 // seconds between reports while driving
	ParamReportIdle  uint32 = 0x0027 // seconds between reports while asleep
	ParamServerPort  uint32 = 0x0018
	ParamSpeedLimit  uint32 = 0x0055 // km/h
	ParamOverSpeedMs uint32 = 0x0056 // seconds over the limit before it counts
)

// SetParameters is 0x8103: write settings. An empty list is legal and means nothing,
// so callers that build one from a form should not send it.
type SetParameters struct {
	Params []Param
}

func (p SetParameters) AppendBody(dst []byte) []byte {
	dst = append(dst, uint8(len(p.Params)))
	for _, item := range p.Params {
		dst = binary.BigEndian.AppendUint32(dst, item.ID)
		dst = append(dst, uint8(len(item.Value)))
		dst = append(dst, item.Value...)
	}
	return dst
}

func (p *SetParameters) Decode(body []byte) error {
	if len(body) < 1 {
		return ErrBodyLength
	}
	count := int(body[0])
	p.Params = p.Params[:0]
	at := 1
	for range count {
		if len(body) < at+5 {
			return ErrBodyLength
		}
		id := binary.BigEndian.Uint32(body[at:])
		n := int(body[at+4])
		if len(body) < at+5+n {
			return ErrBodyLength
		}
		p.Params = append(p.Params, Param{ID: id, Value: body[at+5 : at+5+n]})
		at += 5 + n
	}
	return nil
}

// QueryParameters is 0x8104 with an empty body: every setting the terminal holds.
// QuerySomeParameters is 0x8106: only the ids asked for, which is what a screen wants.
type QuerySomeParameters struct {
	IDs []uint32
}

func (p QuerySomeParameters) AppendBody(dst []byte) []byte {
	dst = append(dst, uint8(len(p.IDs)))
	for _, id := range p.IDs {
		dst = binary.BigEndian.AppendUint32(dst, id)
	}
	return dst
}

// ParameterList is 0x0104, the answer to either query: the serial it answers and the
// settings themselves, in the same shape 0x8103 writes them.
type ParameterList struct {
	Serial uint16
	Params []Param
}

func (p *ParameterList) Decode(body []byte) error {
	if len(body) < 3 {
		return ErrBodyLength
	}
	p.Serial = binary.BigEndian.Uint16(body)
	var rest SetParameters
	rest.Params = p.Params[:0]
	if err := rest.Decode(body[2:]); err != nil {
		return err
	}
	p.Params = rest.Params
	return nil
}

func (p ParameterList) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, p.Serial)
	return SetParameters{Params: p.Params}.AppendBody(dst)
}

// Control is 0x8105: the terminal-wide actions. Formatting a card is not among them —
// the standard has no such command, and vendors put it behind a parameter of their own.
type Control struct {
	Command uint8
	// Argument is only read for ControlUpgrade and ControlConnect, where the standard
	// appends a semicolon-separated list of URL, dial string, address and the rest.
	Argument string
}

// Values of Control.Command, table 32.
const (
	ControlUpgrade   uint8 = 1 // over the air, with the argument naming the package
	ControlConnect   uint8 = 2 // talk to this server instead
	ControlShutdown  uint8 = 3
	ControlReset     uint8 = 4 // reboot
	ControlFactory   uint8 = 5
	ControlCloseGPRS uint8 = 6
	ControlCloseAll  uint8 = 7 // every radio off
)

func (p Control) AppendBody(dst []byte) []byte {
	dst = append(dst, p.Command)
	if p.Command == ControlUpgrade || p.Command == ControlConnect {
		dst = append(dst, p.Argument...)
	}
	return dst
}

func (p *Control) Decode(body []byte) error {
	if len(body) < 1 {
		return ErrBodyLength
	}
	p.Command = body[0]
	p.Argument = string(body[1:])
	return nil
}

// TextMessage is 0x8300: words on the device's own screen or through its speaker.
// The 2019 edition dropped the question message (0x8302), so this is the whole of
// what a platform can say to a cab without an app on a phone.
type TextMessage struct {
	Flags uint8
	// Kind is 1 for a notice and 2 for a service message in the 2019 edition; it is
	// not sent at all on 2013 devices, which have no such field.
	Kind uint8
	// Text is GBK on the wire. The caller encodes it: this package brings no tables.
	Text    []byte
	Version Version
}

// Bits of TextMessage.Flags, table 34.
const (
	TextUrgent  uint8 = 1 << 0
	TextDisplay uint8 = 1 << 2 // show it on the terminal's screen
	TextSpeak   uint8 = 1 << 3 // read it out
	TextAdBoard uint8 = 1 << 4
)

func (p TextMessage) AppendBody(dst []byte) []byte {
	dst = append(dst, p.Flags)
	if p.Version == V2019 {
		dst = append(dst, p.Kind)
	}
	return append(dst, p.Text...)
}

func (p *TextMessage) Decode(body []byte) error {
	if len(body) < 1 {
		return ErrBodyLength
	}
	p.Flags = body[0]
	at := 1
	if p.Version == V2019 {
		if len(body) < 2 {
			return ErrBodyLength
		}
		p.Kind = body[1]
		at = 2
	}
	p.Text = body[at:]
	return nil
}

// CameraShoot is 0x8801: take a picture now. It is the cheapest way to see what a
// camera sees — no media server, no stream, one JPEG back over the same socket.
type CameraShoot struct {
	Channel uint8
	// Shots is how many stills to take. ShootVideo records instead, and ShootStop
	// stops a recording that is running.
	Shots uint16
	// IntervalS is the gap between stills, or the length of the recording in seconds.
	IntervalS uint16
	// Save is 1 to keep the file on the card, 0 to send it up as it is taken.
	Save       uint8
	Resolution uint8
	Quality    uint8 // 1 is best, 10 is worst
	Brightness uint8
	Contrast   uint8
	Saturation uint8
	Chroma     uint8
}

// Values of CameraShoot.Shots that do not mean a number of stills.
const (
	ShootStop  uint16 = 0
	ShootVideo uint16 = 0xFFFF
)

// Values of CameraShoot.Resolution, table 63. The middle of the range is what a
// review screen can use without paying for a photograph nobody zooms into.
const (
	Res320x240  uint8 = 0x01
	Res640x480  uint8 = 0x03
	Res1280x720 uint8 = 0x06
)

func (p CameraShoot) AppendBody(dst []byte) []byte {
	dst = append(dst, p.Channel)
	dst = binary.BigEndian.AppendUint16(dst, p.Shots)
	dst = binary.BigEndian.AppendUint16(dst, p.IntervalS)
	return append(dst, p.Save, p.Resolution, p.Quality,
		p.Brightness, p.Contrast, p.Saturation, p.Chroma)
}

func (p *CameraShoot) Decode(body []byte) error {
	if len(body) < 12 {
		return ErrBodyLength
	}
	p.Channel = body[0]
	p.Shots = binary.BigEndian.Uint16(body[1:])
	p.IntervalS = binary.BigEndian.Uint16(body[3:])
	p.Save, p.Resolution, p.Quality = body[5], body[6], body[7]
	p.Brightness, p.Contrast, p.Saturation, p.Chroma = body[8], body[9], body[10], body[11]
	return nil
}

// ShootReply is 0x0805: what the camera did with the order, and the ids of the files
// it produced. The files themselves arrive as 0x0801, or stay on the card to be asked
// for later, depending on the Save flag of the order.
type ShootReply struct {
	Serial uint16
	Result uint8 // 0 taken, 1 channel busy, 2 no such channel
	IDs    []uint32
}

func (p *ShootReply) Decode(body []byte) error {
	if len(body) < 3 {
		return ErrBodyLength
	}
	p.Serial = binary.BigEndian.Uint16(body)
	p.Result = body[2]
	p.IDs = p.IDs[:0]
	if p.Result != 0 || len(body) < 5 {
		return nil
	}
	count := int(binary.BigEndian.Uint16(body[3:]))
	if len(body) < 5+count*4 {
		return ErrBodyLength
	}
	for i := range count {
		p.IDs = append(p.IDs, binary.BigEndian.Uint32(body[5+i*4:]))
	}
	return nil
}

func (p ShootReply) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, p.Serial)
	dst = append(dst, p.Result)
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(p.IDs)))
	for _, id := range p.IDs {
		dst = binary.BigEndian.AppendUint32(dst, id)
	}
	return dst
}

// Multimedia is 0x0801: a still, a recording or an audio clip, with the position the
// device was at when it took it. Data aliases the message body like everything else here.
type Multimedia struct {
	ID      uint32
	Kind    uint8 // 0 image, 1 audio, 2 video
	Format  uint8 // 0 JPEG, 1 TIF, 2 MP3, 3 WAV, 4 WMV
	Event   uint8
	Channel uint8
	// Position is the 28-byte basic part of a location report, decoded.
	Position Location
	Data     []byte
}

// Values of Multimedia.Event, table 63: why the file exists.
const (
	MediaEventManual    uint8 = 0 // the platform asked for it
	MediaEventTimed     uint8 = 1
	MediaEventDistance  uint8 = 2
	MediaEventDoor      uint8 = 4
	MediaEventRobbery   uint8 = 6
	MediaEventCollision uint8 = 7
)

// Extension names the file extension the format byte stands for, so a stored file is
// openable by name instead of by guesswork.
func (p Multimedia) Extension() string {
	switch p.Format {
	case 0:
		return ".jpg"
	case 1:
		return ".tif"
	case 2:
		return ".mp3"
	case 3:
		return ".wav"
	case 4:
		return ".wmv"
	}
	return ".bin"
}

func (p *Multimedia) Decode(body []byte) error {
	if len(body) < 8+locationBase {
		return ErrBodyLength
	}
	p.ID = binary.BigEndian.Uint32(body)
	p.Kind, p.Format, p.Event, p.Channel = body[4], body[5], body[6], body[7]
	if err := p.Position.Decode(body[8 : 8+locationBase]); err != nil {
		return err
	}
	p.Data = body[8+locationBase:]
	return nil
}

func (p Multimedia) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, p.ID)
	dst = append(dst, p.Kind, p.Format, p.Event, p.Channel)
	dst = p.Position.AppendBody(dst)
	return append(dst, p.Data...)
}

// MultimediaReply is 0x8800: the platform took the file. Sending it with no retries
// listed is the whole of the acknowledgement; the list is for a fragmented upload.
type MultimediaReply struct {
	ID      uint32
	Retries []uint16
}

func (p MultimediaReply) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, p.ID)
	if len(p.Retries) == 0 {
		return dst
	}
	dst = append(dst, uint8(len(p.Retries)))
	for _, n := range p.Retries {
		dst = binary.BigEndian.AppendUint16(dst, n)
	}
	return dst
}

func (p *MultimediaReply) Decode(body []byte) error {
	if len(body) < 4 {
		return ErrBodyLength
	}
	p.ID = binary.BigEndian.Uint32(body)
	p.Retries = p.Retries[:0]
	if len(body) < 5 {
		return nil
	}
	count := int(body[4])
	if len(body) < 5+count*2 {
		return ErrBodyLength
	}
	for i := range count {
		p.Retries = append(p.Retries, binary.BigEndian.Uint16(body[5+i*2:]))
	}
	return nil
}

// PTZ is the family 0x9301–0x9306: rotate, focus, iris, wiper, lamp, zoom. They share
// a shape — a channel, what to do, how much — so they share a type rather than six.
type PTZ struct {
	Command MsgID
	Channel uint8
	// Action is the direction for a rotation and the adjustment for everything else;
	// Speed is only read for a rotation, where the standard gives it its own byte.
	Action uint8
	Speed  uint8
}

// Values of PTZ.Action for MsgPTZRotate, table 54.
const (
	PTZStop  uint8 = 0
	PTZUp    uint8 = 1
	PTZDown  uint8 = 2
	PTZLeft  uint8 = 3
	PTZRight uint8 = 4
)

// Values of PTZ.Action for the adjustments: zoom, focus, iris, wiper and lamp all use
// the same two-valued byte.
const (
	PTZIncrease uint8 = 0
	PTZDecrease uint8 = 1
	PTZOff      uint8 = 0
	PTZOn       uint8 = 1
)

func (p PTZ) AppendBody(dst []byte) []byte {
	dst = append(dst, p.Channel, p.Action)
	if p.Command == MsgPTZRotate {
		dst = append(dst, p.Speed)
	}
	return dst
}

func (p *PTZ) Decode(body []byte) error {
	if len(body) < 2 {
		return ErrBodyLength
	}
	p.Channel, p.Action = body[0], body[1]
	if len(body) > 2 {
		p.Speed = body[2]
	}
	return nil
}
