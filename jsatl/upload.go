// ABOUTME: The attachment conversation: the platform asks (0x9208), the camera dials in and uploads.
// ABOUTME: File bytes arrive outside the 0x7e framing, in packets with their own magic and an offset.
package jsatl

import (
	"bytes"
	"encoding/binary"

	"github.com/assettrackhq/jt808"
)

// alarmIDLen is the platform's own name for an alarm, carried in 0x9208 and echoed in
// 0x1210. The standard fixes it at 32 bytes, NUL-padded.
const alarmIDLen = 32

// Request is 0x9208: the message that makes a camera dial the attachment server and
// upload what it kept for an alarm. It is the only way a clip ever leaves the device.
type Request struct {
	Host    string
	TCPPort uint16
	UDPPort uint16
	Sign    Sign
	// AlarmID is the platform's name for the alarm. Cameras echo it in the 0x1210 that
	// opens the upload, which is how the files are tied back to the event.
	AlarmID string
	// Reserved is sixteen bytes in the standard. Some firmware checks the length.
	Reserved [16]byte
}

func (r Request) AppendBody(dst []byte) []byte {
	dst = append(dst, uint8(len(r.Host)))
	dst = append(dst, r.Host...)
	dst = binary.BigEndian.AppendUint16(dst, r.TCPPort)
	dst = binary.BigEndian.AppendUint16(dst, r.UDPPort)
	dst = r.Sign.Append(dst)
	dst = appendFixed(dst, r.AlarmID, alarmIDLen)
	return append(dst, r.Reserved[:]...)
}

func (r *Request) Decode(body []byte) error {
	if len(body) < 1 {
		return jt808.ErrBodyLength
	}
	n := int(body[0])
	if len(body) < 1+n+4+signLen+alarmIDLen {
		return jt808.ErrBodyLength
	}
	r.Host = string(body[1 : 1+n])
	rest := body[1+n:]
	r.TCPPort = binary.BigEndian.Uint16(rest)
	r.UDPPort = binary.BigEndian.Uint16(rest[2:])
	r.Sign.Decode(rest[4:])
	r.AlarmID = trimNUL(rest[4+signLen : 4+signLen+alarmIDLen])
	return nil
}

// FileList is 0x1210: the first message of an upload session. It names the alarm and
// everything the camera is about to send.
type FileList struct {
	Terminal string
	Sign     Sign
	AlarmID  string
	// Kind is 0x00 for a normal alarm attachment upload.
	Kind  uint8
	Files []FileEntry
}

type FileEntry struct {
	Name string
	Size uint32
}

func (f *FileList) Decode(body []byte) error {
	if len(body) < terminalIDLen+signLen+alarmIDLen+2 {
		return jt808.ErrBodyLength
	}
	f.Terminal = trimNUL(body[:terminalIDLen])
	f.Sign.Decode(body[terminalIDLen:])
	at := terminalIDLen + signLen
	f.AlarmID = trimNUL(body[at : at+alarmIDLen])
	at += alarmIDLen
	f.Kind = body[at]
	count := int(body[at+1])
	at += 2

	f.Files = f.Files[:0]
	for range count {
		if at+1 > len(body) {
			return jt808.ErrBodyLength
		}
		n := int(body[at])
		if at+1+n+4 > len(body) {
			return jt808.ErrBodyLength
		}
		f.Files = append(f.Files, FileEntry{
			Name: string(body[at+1 : at+1+n]),
			Size: binary.BigEndian.Uint32(body[at+1+n:]),
		})
		at += 1 + n + 4
	}
	return nil
}

func (f FileList) AppendBody(dst []byte) []byte {
	dst = appendFixed(dst, f.Terminal, terminalIDLen)
	dst = f.Sign.Append(dst)
	dst = appendFixed(dst, f.AlarmID, alarmIDLen)
	dst = append(dst, f.Kind, uint8(len(f.Files)))
	for _, e := range f.Files {
		dst = append(dst, uint8(len(e.Name)))
		dst = append(dst, e.Name...)
		dst = binary.BigEndian.AppendUint32(dst, e.Size)
	}
	return dst
}

// File types of 0x1211 and 0x1212.
const (
	FileImage uint8 = 0x00
	FileAudio uint8 = 0x01
	FileVideo uint8 = 0x02
	FileText  uint8 = 0x03
	FileOther uint8 = 0x04
)

// FileInfo is 0x1211 before a file, and 0x1212 after it.
type FileInfo struct {
	Name string
	Type uint8
	Size uint32
}

func (f *FileInfo) Decode(body []byte) error {
	if len(body) < 6 {
		return jt808.ErrBodyLength
	}
	n := int(body[0])
	if len(body) < 1+n+5 {
		return jt808.ErrBodyLength
	}
	f.Name = string(body[1 : 1+n])
	f.Type = body[1+n]
	f.Size = binary.BigEndian.Uint32(body[2+n:])
	return nil
}

func (f FileInfo) AppendBody(dst []byte) []byte {
	dst = append(dst, uint8(len(f.Name)))
	dst = append(dst, f.Name...)
	dst = append(dst, f.Type)
	return binary.BigEndian.AppendUint32(dst, f.Size)
}

// Segment is a run of bytes the platform did not receive.
type Segment struct {
	Offset uint32
	Length uint32
}

// FileReply is 0x9212: the platform's answer to a 0x1212. Listing segments asks the
// camera to send those runs again; an empty list closes the file.
type FileReply struct {
	Name    string
	Type    uint8
	Result  uint8 // 0 finished, 1 needs the segments below
	Missing []Segment
}

func (f FileReply) AppendBody(dst []byte) []byte {
	dst = append(dst, uint8(len(f.Name)))
	dst = append(dst, f.Name...)
	dst = append(dst, f.Type, f.Result, uint8(len(f.Missing)))
	for _, s := range f.Missing {
		dst = binary.BigEndian.AppendUint32(dst, s.Offset)
		dst = binary.BigEndian.AppendUint32(dst, s.Length)
	}
	return dst
}

func (f *FileReply) Decode(body []byte) error {
	if len(body) < 4 {
		return jt808.ErrBodyLength
	}
	n := int(body[0])
	if len(body) < 4+n {
		return jt808.ErrBodyLength
	}
	f.Name = string(body[1 : 1+n])
	f.Type, f.Result = body[1+n], body[2+n]
	count := int(body[3+n])
	if len(body) < 4+n+8*count {
		return jt808.ErrBodyLength
	}
	f.Missing = f.Missing[:0]
	for i := range count {
		at := 4 + n + 8*i
		f.Missing = append(f.Missing, Segment{
			Offset: binary.BigEndian.Uint32(body[at:]),
			Length: binary.BigEndian.Uint32(body[at+4:]),
		})
	}
	return nil
}

// Magic opens every data packet on the attachment channel. File bytes travel outside
// the 0x7e framing, which is why a reader there has to look for this first.
var Magic = [4]byte{0x30, 0x31, 0x63, 0x64}

// StreamHeader is the fixed part of a data packet: magic, the file name in fifty
// NUL-padded bytes, and where this run of bytes belongs.
const StreamHeader = 4 + 50 + 4 + 4

// StreamNameLen is the width of the file-name field in a data packet.
const StreamNameLen = 50

// Packet is one run of a file's bytes. Name and Data alias the read buffer.
type Packet struct {
	Name   []byte
	Offset uint32
	Data   []byte
}

// DecodePacket reads one data packet. It returns how many bytes of buf the packet
// used; zero means buf does not hold a whole one yet, and false means it does not
// begin with the magic at all.
func DecodePacket(buf []byte, p *Packet) (used int, ok bool) {
	if len(buf) < 4 {
		return 0, true // too short to tell — read more
	}
	if !bytes.Equal(buf[:4], Magic[:]) {
		return 0, false
	}
	if len(buf) < StreamHeader {
		return 0, true
	}
	// Compared as unsigned: on a 32-bit platform int(size) goes negative.
	size := binary.BigEndian.Uint32(buf[58:])
	if uint64(len(buf)-StreamHeader) < uint64(size) {
		return 0, true
	}
	p.Name = bytes.TrimRight(buf[4:54], "\x00")
	p.Offset = binary.BigEndian.Uint32(buf[54:])
	n := StreamHeader + int(size)
	p.Data = buf[StreamHeader:n]
	return n, true
}

// AppendPacket writes a data packet the way a camera sends one.
func AppendPacket(dst []byte, name string, offset uint32, data []byte) []byte {
	dst = append(dst, Magic[:]...)
	dst = appendFixed(dst, name, StreamNameLen)
	dst = binary.BigEndian.AppendUint32(dst, offset)
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(data)))
	return append(dst, data...)
}

func trimNUL(b []byte) string { return string(bytes.Trim(b, "\x00")) }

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
