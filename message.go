// ABOUTME: The message header and the ids: what every frame carries before its body.
// ABOUTME: A decoded header keeps the device's raw terminal number so a reply goes back byte-identical.
package jt808

import (
	"encoding/binary"
	"strconv"
)

// MaxBody is the largest body one packet can declare: the length field is ten bits.
// Longer messages travel as fragments.
const MaxBody = 1 << 10

// Version is the edition of the standard a device speaks. 2011 and 2013 share a header
// and differ only in a few bodies; 2019 changed the header itself.
type Version uint8

const (
	V2013 Version = 0
	V2019 Version = 1
)

func (v Version) String() string {
	if v == V2019 {
		return "2019"
	}
	return "2013"
}

// PhoneLen is the width of the terminal number field in this edition.
func (v Version) PhoneLen() int {
	if v == V2019 {
		return 10
	}
	return 6
}

type MsgID uint16

// The messages this package can build or read. The rest of the standard travels
// through as an id and a body — the server hands those to the application unparsed.
const (
	MsgTerminalReply MsgID = 0x0001
	MsgHeartbeat     MsgID = 0x0002
	MsgUnregister    MsgID = 0x0003
	MsgRegister      MsgID = 0x0100
	MsgAuth          MsgID = 0x0102
	MsgParameterList MsgID = 0x0104
	MsgLocation      MsgID = 0x0200
	MsgLocationBatch MsgID = 0x0704
	MsgMediaEvent    MsgID = 0x0800
	MsgMultimedia    MsgID = 0x0801
	MsgShootReply    MsgID = 0x0805
	MsgAVAttributes  MsgID = 0x1003
	MsgResourceList  MsgID = 0x1205
	MsgFTPUploadDone MsgID = 0x1206
	MsgCalendar      MsgID = 0x120F
	MsgAOVList       MsgID = 0x1215
	MsgAlarmFiles    MsgID = 0x1210
	MsgFileInfo      MsgID = 0x1211
	MsgFileDone      MsgID = 0x1212

	MsgPlatformReply   MsgID = 0x8001
	MsgRegisterReply   MsgID = 0x8100
	MsgSetParams       MsgID = 0x8103
	MsgQueryParams     MsgID = 0x8104
	MsgControl         MsgID = 0x8105
	MsgQuerySomeParams MsgID = 0x8106
	MsgTextMessage     MsgID = 0x8300
	MsgMediaReply      MsgID = 0x8800
	MsgCameraShoot     MsgID = 0x8801
	MsgQueryAV         MsgID = 0x9003
	MsgLiveVideo       MsgID = 0x9101
	MsgLiveControl     MsgID = 0x9102
	MsgStreamStatus    MsgID = 0x9105
	MsgPlayback        MsgID = 0x9201
	MsgPlaybackControl MsgID = 0x9202
	MsgQueryResources  MsgID = 0x9205
	MsgFTPUpload       MsgID = 0x9206
	MsgUploadControl   MsgID = 0x9207
	MsgAlarmUpload     MsgID = 0x9208
	MsgQueryCalendar   MsgID = 0x920F
	MsgFileDoneReply   MsgID = 0x9212
	MsgQueryAOV        MsgID = 0x9215
	MsgPTZRotate       MsgID = 0x9301
	MsgPTZFocus        MsgID = 0x9302
	MsgPTZIris         MsgID = 0x9303
	MsgPTZWiper        MsgID = 0x9304
	MsgPTZLamp         MsgID = 0x9305
	MsgPTZZoom         MsgID = 0x9306
)

func (id MsgID) String() string {
	var name string
	switch id {
	case MsgTerminalReply:
		name = "terminal reply"
	case MsgHeartbeat:
		name = "heartbeat"
	case MsgUnregister:
		name = "unregister"
	case MsgRegister:
		name = "register"
	case MsgAuth:
		name = "auth"
	case MsgLocation:
		name = "location"
	case MsgLocationBatch:
		name = "location batch"
	case MsgParameterList:
		name = "parameter list"
	case MsgMediaEvent:
		name = "media event"
	case MsgMultimedia:
		name = "multimedia"
	case MsgShootReply:
		name = "shoot reply"
	case MsgAVAttributes:
		name = "av attributes"
	case MsgResourceList:
		name = "resource list"
	case MsgFTPUploadDone:
		name = "ftp upload done"
	case MsgCalendar:
		name = "calendar"
	case MsgAOVList:
		name = "aov list"
	case MsgAlarmFiles:
		name = "alarm files"
	case MsgFileInfo:
		name = "file info"
	case MsgFileDone:
		name = "file done"
	case MsgPlatformReply:
		name = "platform reply"
	case MsgRegisterReply:
		name = "register reply"
	case MsgSetParams:
		name = "set parameters"
	case MsgQueryParams:
		name = "query parameters"
	case MsgQuerySomeParams:
		name = "query some parameters"
	case MsgControl:
		name = "terminal control"
	case MsgTextMessage:
		name = "text message"
	case MsgMediaReply:
		name = "multimedia reply"
	case MsgCameraShoot:
		name = "camera shoot"
	case MsgQueryAV:
		name = "query av attributes"
	case MsgLiveVideo:
		name = "live video"
	case MsgLiveControl:
		name = "live control"
	case MsgStreamStatus:
		name = "stream status"
	case MsgPlayback:
		name = "playback"
	case MsgPlaybackControl:
		name = "playback control"
	case MsgQueryResources:
		name = "query resources"
	case MsgFTPUpload:
		name = "ftp upload"
	case MsgUploadControl:
		name = "upload control"
	case MsgQueryCalendar:
		name = "query calendar"
	case MsgQueryAOV:
		name = "query aov"
	case MsgAlarmUpload:
		name = "alarm upload"
	case MsgFileDoneReply:
		name = "file done reply"
	case MsgPTZRotate:
		name = "ptz rotate"
	case MsgPTZFocus:
		name = "ptz focus"
	case MsgPTZIris:
		name = "ptz iris"
	case MsgPTZWiper:
		name = "ptz wiper"
	case MsgPTZLamp:
		name = "ptz lamp"
	case MsgPTZZoom:
		name = "ptz zoom"
	default:
		return "0x" + pad4(uint16(id))
	}
	return "0x" + pad4(uint16(id)) + " " + name
}

func pad4(v uint16) string {
	s := strconv.FormatUint(uint64(v), 16)
	return "0000"[len(s):] + s
}

// Header is the fixed part of every message.
type Header struct {
	ID      MsgID
	Version Version
	// Phone is the terminal number as it came off the wire, still BCD. It is kept raw
	// so a reply echoes exactly what the device sent — decoding and re-encoding a
	// number a terminal padded its own way is how a session ends up unaddressable.
	Phone   []byte
	Serial  uint16
	Encrypt uint8
	// Total and Index describe a fragmented message; Total is zero when there is none.
	Total, Index uint16
}

// Decode reads a header out of an unescaped packet and returns where the body starts.
func (h *Header) Decode(packet []byte) (int, error) {
	if len(packet) < 5 {
		return 0, ErrShortFrame
	}
	h.ID = MsgID(binary.BigEndian.Uint16(packet))
	property := binary.BigEndian.Uint16(packet[2:])
	h.Version = Version(property >> 14 & 1)
	h.Encrypt = uint8(property >> 10 & 0b111)
	bodyLen := int(property & (MaxBody - 1))

	at := 4
	if h.Version == V2019 {
		at = 5 // the version byte itself
	}
	phoneLen := h.Version.PhoneLen()
	if len(packet) < at+phoneLen+2 {
		return 0, ErrShortFrame
	}
	h.Phone = packet[at : at+phoneLen]
	at += phoneLen
	h.Serial = binary.BigEndian.Uint16(packet[at:])
	at += 2

	h.Total, h.Index = 0, 0
	if property>>13&1 == 1 {
		if len(packet) < at+4 {
			return 0, ErrShortFrame
		}
		h.Total = binary.BigEndian.Uint16(packet[at:])
		h.Index = binary.BigEndian.Uint16(packet[at+2:])
		at += 4
	}
	if at+bodyLen+1 != len(packet) {
		return 0, ErrBodyLength
	}
	return at, nil
}

// Reply is the header of a platform answer to this message: the same device, the same
// dialect, the platform's own serial.
func (h Header) Reply(id MsgID, serial uint16) Header {
	return Header{ID: id, Version: h.Version, Phone: h.Phone, Serial: serial}
}

// Message is one decoded message. Body aliases the buffer it was read from.
type Message struct {
	Header Header
	Body   []byte
}

// Decode reads a whole packet: header, body, and the checksum byte at the end.
func (m *Message) Decode(packet []byte) error {
	at, err := m.Header.Decode(packet)
	if err != nil {
		return err
	}
	m.Body = packet[at : len(packet)-1]
	return nil
}

// Clone copies the message so it outlives the buffer it was decoded from. Waiting for
// a device's answer needs this; handling one in place does not.
func (m *Message) Clone() *Message {
	out := &Message{Header: m.Header}
	buf := make([]byte, len(m.Header.Phone)+len(m.Body))
	out.Header.Phone = buf[:copy(buf, m.Header.Phone)]
	out.Body = buf[len(m.Header.Phone):]
	copy(out.Body, m.Body)
	return out
}

// AppendPacket appends one complete frame — header, body, checksum, delimiters.
func AppendPacket(dst []byte, h Header, body []byte) ([]byte, error) {
	if len(body) > MaxBody-1 {
		return dst, ErrBodyLength
	}
	var buf [24]byte
	packet := buf[:0]
	packet = binary.BigEndian.AppendUint16(packet, uint16(h.ID))

	property := uint16(len(body)) | uint16(h.Encrypt&0b111)<<10 | uint16(h.Version&1)<<14
	if h.Total > 0 {
		property |= 1 << 13
	}
	packet = binary.BigEndian.AppendUint16(packet, property)
	if h.Version == V2019 {
		packet = append(packet, 0x01)
	}
	packet = appendPhoneField(packet, h.Phone, h.Version.PhoneLen())
	packet = binary.BigEndian.AppendUint16(packet, h.Serial)
	if h.Total > 0 {
		packet = binary.BigEndian.AppendUint16(packet, h.Total)
		packet = binary.BigEndian.AppendUint16(packet, h.Index)
	}

	// The checksum covers header and body together, so they are escaped as one run.
	dst = append(dst, Delimiter)
	dst = appendEscaped(dst, packet)
	dst = appendEscaped(dst, body)
	dst = appendEscaped(dst, []byte{Checksum(packet) ^ Checksum(body)})
	return append(dst, Delimiter), nil
}

// appendPhoneField writes the terminal number in exactly size bytes, left-padding a
// short one and keeping the tail of a long one.
func appendPhoneField(dst, phone []byte, size int) []byte {
	switch {
	case len(phone) == size:
		return append(dst, phone...)
	case len(phone) > size:
		return append(dst, phone[len(phone)-size:]...)
	}
	for range size - len(phone) {
		dst = append(dst, 0)
	}
	return append(dst, phone...)
}
