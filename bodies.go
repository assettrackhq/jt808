// ABOUTME: The short bodies both sides exchange: replies, registration, authentication.
// ABOUTME: Text fields stay as bytes where the standard says GBK — this package brings no encoding tables.
package jt808

import (
	"bytes"
	"encoding/binary"
)

// GeneralReply is 0x0001 from a terminal and 0x8001 from a platform: the same five
// bytes both ways, answering a message by its serial.
type GeneralReply struct {
	Serial uint16
	ID     MsgID
	Result uint8
}

// Result values of a general reply.
const (
	ResultOK          uint8 = 0
	ResultFailure     uint8 = 1
	ResultBadMessage  uint8 = 2
	ResultUnsupported uint8 = 3
)

func (r *GeneralReply) Decode(body []byte) error {
	if len(body) < 5 {
		return ErrBodyLength
	}
	r.Serial = binary.BigEndian.Uint16(body)
	r.ID = MsgID(binary.BigEndian.Uint16(body[2:]))
	r.Result = body[4]
	return nil
}

func (r GeneralReply) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, r.Serial)
	dst = binary.BigEndian.AppendUint16(dst, uint16(r.ID))
	return append(dst, r.Result)
}

// Register is 0x0100. The field widths changed in every edition, which is why the
// header's version has to be passed in rather than guessed from the length.
type Register struct {
	Province     uint16
	City         uint16
	Manufacturer string
	Model        string
	TerminalID   string
	PlateColour  uint8
	// Plate is GBK as the standard defines it, left as bytes so this package needs no
	// encoding tables. Colour zero means the vehicle is not registered yet and the
	// plate is empty.
	Plate []byte
}

func (r *Register) Decode(body []byte, v Version) error {
	mfr, model, id := 5, 20, 7
	if v == V2019 {
		mfr, model, id = 11, 30, 30
	}
	if len(body) < 4+mfr+model+id+1 {
		return ErrBodyLength
	}
	r.Province = binary.BigEndian.Uint16(body)
	r.City = binary.BigEndian.Uint16(body[2:])
	at := 4
	r.Manufacturer, at = trimmed(body, at, mfr)
	r.Model, at = trimmed(body, at, model)
	r.TerminalID, at = trimmed(body, at, id)
	r.PlateColour = body[at]
	r.Plate = body[at+1:]
	return nil
}

func (r Register) AppendBody(dst []byte, v Version) []byte {
	mfr, model, id := 5, 20, 7
	if v == V2019 {
		mfr, model, id = 11, 30, 30
	}
	dst = binary.BigEndian.AppendUint16(dst, r.Province)
	dst = binary.BigEndian.AppendUint16(dst, r.City)
	dst = appendFixed(dst, r.Manufacturer, mfr)
	dst = appendFixed(dst, r.Model, model)
	dst = appendFixed(dst, r.TerminalID, id)
	dst = append(dst, r.PlateColour)
	return append(dst, r.Plate...)
}

// RegisterReply is 0x8100: the authentication code a terminal then presents.
type RegisterReply struct {
	Serial uint16
	Result uint8
	Code   string
}

// Results of a registration.
const (
	RegisterOK          uint8 = 0
	RegisterNoVehicle   uint8 = 1
	RegisterVehicleUsed uint8 = 2
	RegisterNoTerminal  uint8 = 3
	RegisterTerminalUse uint8 = 4
)

func (r *RegisterReply) Decode(body []byte) error {
	if len(body) < 3 {
		return ErrBodyLength
	}
	r.Serial = binary.BigEndian.Uint16(body)
	r.Result = body[2]
	r.Code = string(body[3:])
	return nil
}

func (r RegisterReply) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, r.Serial)
	dst = append(dst, r.Result)
	if r.Result != RegisterOK {
		return dst // a refusal carries no code
	}
	return append(dst, r.Code...)
}

// Auth is 0x0102. Before 2019 the body was the code and nothing else.
type Auth struct {
	Code     string
	IMEI     string
	Software string
}

func (a *Auth) Decode(body []byte, v Version) error {
	if v != V2019 {
		a.Code, a.IMEI, a.Software = string(body), "", ""
		return nil
	}
	if len(body) < 1 {
		return ErrBodyLength
	}
	n := int(body[0])
	if len(body) < 1+n+15+20 {
		return ErrBodyLength
	}
	a.Code = string(body[1 : 1+n])
	a.IMEI = string(body[1+n : 1+n+15])
	a.Software = string(bytes.TrimRight(body[1+n+15:1+n+35], "\x00"))
	return nil
}

func (a Auth) AppendBody(dst []byte, v Version) []byte {
	if v != V2019 {
		return append(dst, a.Code...)
	}
	dst = append(dst, uint8(len(a.Code)))
	dst = append(dst, a.Code...)
	dst = appendFixed(dst, a.IMEI, 15)
	return appendFixed(dst, a.Software, 20)
}

// trimmed reads a fixed-width field padded with NULs.
func trimmed(body []byte, at, size int) (string, int) {
	return string(bytes.TrimRight(body[at:at+size], "\x00")), at + size
}

// appendFixed writes a string into exactly size bytes, padding or cutting it.
func appendFixed(dst []byte, s string, size int) []byte {
	if len(s) >= size {
		return append(dst, s[:size]...)
	}
	dst = append(dst, s...)
	for range size - len(s) {
		dst = append(dst, 0)
	}
	return dst
}
