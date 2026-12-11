// ABOUTME: JT/T 1078: the messages that ask a camera for video and the answers it gives.
// ABOUTME: A live stream, a playback, a listing of the card and an FTP upload off it.
package jt808

import "encoding/binary"

// LiveVideo is 0x9101: stream channel N to this media server, now.
type LiveVideo struct {
	Host    string
	TCPPort uint16
	UDPPort uint16
	Channel uint8
	// Data says what the session carries: video, or one of the two directions of
	// speech. It is not a quality setting — see the constants.
	Data uint8
	// Stream is 0 for the main stream, 1 for the sub stream a phone can watch.
	Stream uint8
}

// Values of LiveVideo.Data. Two and three are the intercom: the camera opens a
// microphone, not a quieter stream. Asking for 2 and expecting audio-only playback is
// the mistake this list exists to prevent.
const (
	AudioAndVideo uint8 = 0
	VideoOnly     uint8 = 1
	TwoWayTalk    uint8 = 2 // the driver hears the office and answers
	ListenIn      uint8 = 3 // the office hears the cab, the cab hears nothing
	Broadcast     uint8 = 4 // the office speaks to many cabs at once
	Passthrough   uint8 = 5
)

// Values of LiveVideo.Stream. The card messages number their streams differently — see
// CardStreamMain below, and do not reach for these two there.
const (
	MainStream uint8 = 0
	SubStream  uint8 = 1
)

// Values of the stream field on the card messages: 0x9201 playback, 0x9205 query and
// 0x9206 upload. The standard numbers them from one there and keeps zero for "whichever
// the card has", which is the opposite of the live numbering above.
const (
	CardStreamEither uint8 = 0
	CardStreamMain   uint8 = 1
	CardStreamSub    uint8 = 2
)

// Values of the media field on the card messages. Pulling audio nobody asked for costs
// mobile data and needs a legal basis of its own, so CardVideoOnly is what a platform
// should send unless the cab recording is deliberate.
const (
	CardAudioAndVideo uint8 = 0
	CardAudioOnly     uint8 = 1
	CardVideoOnly     uint8 = 2
	CardEither        uint8 = 3
	// Two kinds only 0x9206 takes, and only on firmware built for them (the EZ427
	// build names both): the low-resolution thumbnail recording and the GPS track the
	// camera keeps beside the video.
	CardThumbnail uint8 = 6
	CardGPSTrack  uint8 = 9
)

// Bits of FTPUpload.When, table 26: the links the camera may upload over, OR-ed
// together. A camera given none of the three link bits has no link it may use.
const (
	UploadOverWiFi     uint8 = 1 << 0
	UploadOverLAN      uint8 = 1 << 1
	UploadOverCellular uint8 = 1 << 2
	// UploadEncrypted says the FTP user and password travel encrypted, by an
	// algorithm the standard leaves to the vendor.
	UploadEncrypted uint8 = 1 << 3
)

// The four values below read the field as a schedule, which it is not: it is the bit
// set above, and these are its values 0 to 3.
const (
	// Deprecated: no link bit is set; use UploadOverCellular and the others.
	UploadNow uint8 = 0
	// Deprecated: the same byte as UploadOverWiFi.
	UploadWhenLinked uint8 = 1
	// Deprecated: the same byte as UploadOverLAN.
	UploadWhenParked uint8 = 2
	// Deprecated: the same byte as UploadOverWiFi|UploadOverLAN, which never uploads
	// over the mobile network.
	UploadNowAndCarry uint8 = 3
)

func (p LiveVideo) AppendBody(dst []byte) []byte {
	dst = appendAddr(dst, p.Host, p.TCPPort, p.UDPPort)
	return append(dst, p.Channel, p.Data, p.Stream)
}

func (p *LiveVideo) Decode(body []byte) error {
	host, rest, err := decodeAddr(body)
	if err != nil || len(rest) < 7 {
		return ErrBodyLength
	}
	p.Host = host
	p.TCPPort = binary.BigEndian.Uint16(rest)
	p.UDPPort = binary.BigEndian.Uint16(rest[2:])
	p.Channel, p.Data, p.Stream = rest[4], rest[5], rest[6]
	return nil
}

// LiveControl is 0x9102: close a stream, switch to the other one, pause a playback.
type LiveControl struct {
	Channel uint8
	Command uint8
	// CloseBit says what to close for CloseStream: 0 both directions, 1 the video,
	// 2 the speech.
	CloseBit uint8
	Stream   uint8
}

// Values of LiveControl.Command, table 22.
const (
	CloseStream  uint8 = 0
	SwitchStream uint8 = 1
	PausePlay    uint8 = 2
	ResumePlay   uint8 = 3
	CloseTalk    uint8 = 4
)

func (p LiveControl) AppendBody(dst []byte) []byte {
	return append(dst, p.Channel, p.Command, p.CloseBit, p.Stream)
}

func (p *LiveControl) Decode(body []byte) error {
	if len(body) < 4 {
		return ErrBodyLength
	}
	p.Channel, p.Command, p.CloseBit, p.Stream = body[0], body[1], body[2], body[3]
	return nil
}

// StreamStatus is 0x9105: the platform tells the camera how much of a live stream is
// being lost on the way, so a camera that adapts can drop to a lower bitrate.
type StreamStatus struct {
	Channel uint8
	Loss    uint8 // percent of packets lost
}

func (p StreamStatus) AppendBody(dst []byte) []byte {
	return append(dst, p.Channel, p.Loss)
}

func (p *StreamStatus) Decode(body []byte) error {
	if len(body) < 2 {
		return ErrBodyLength
	}
	p.Channel, p.Loss = body[0], body[1]
	return nil
}

// Playback is 0x9201: stream what is on the card to the media server.
type Playback struct {
	Host     string
	TCPPort  uint16
	UDPPort  uint16
	Channel  uint8
	Media    uint8 // 0 audio and video, 1 audio, 2 video, 3 either
	Stream   uint8
	Storage  uint8 // 0 either, 1 main, 2 backup
	Way      uint8 // 0 normal, 1 fast forward, 2 rewind, 3 by key frame, 4 single frame
	Speed    uint8 // for fast forward and rewind; see Speed1x
	From, To Time
}

func (p Playback) AppendBody(dst []byte) []byte {
	dst = appendAddr(dst, p.Host, p.TCPPort, p.UDPPort)
	dst = append(dst, p.Channel, p.Media, p.Stream, p.Storage, p.Way, p.Speed)
	dst = p.From.AppendBCD(dst)
	return p.To.AppendBCD(dst)
}

func (p *Playback) Decode(body []byte) error {
	host, rest, err := decodeAddr(body)
	if err != nil || len(rest) < 4+6+12 {
		return ErrBodyLength
	}
	p.Host = host
	p.TCPPort = binary.BigEndian.Uint16(rest)
	p.UDPPort = binary.BigEndian.Uint16(rest[2:])
	p.Channel, p.Media, p.Stream = rest[4], rest[5], rest[6]
	p.Storage, p.Way, p.Speed = rest[7], rest[8], rest[9]
	p.From, _ = DecodeTime(rest[10:])
	p.To, _ = DecodeTime(rest[16:])
	return nil
}

// QueryResources is 0x9205: what does the card hold for this window.
type QueryResources struct {
	Channel  uint8
	From, To Time
	Alarm    uint64
	Media    uint8
	Stream   uint8
	Storage  uint8
}

func (p QueryResources) AppendBody(dst []byte) []byte {
	dst = append(dst, p.Channel)
	dst = p.From.AppendBCD(dst)
	dst = p.To.AppendBCD(dst)
	dst = binary.BigEndian.AppendUint64(dst, p.Alarm)
	return append(dst, p.Media, p.Stream, p.Storage)
}

func (p *QueryResources) Decode(body []byte) error {
	if len(body) < 24 {
		return ErrBodyLength
	}
	p.Channel = body[0]
	p.From, _ = DecodeTime(body[1:])
	p.To, _ = DecodeTime(body[7:])
	p.Alarm = binary.BigEndian.Uint64(body[13:])
	p.Media, p.Stream, p.Storage = body[21], body[22], body[23]
	return nil
}

// Resource is one window the card holds, as reported by 0x1205.
type Resource struct {
	Channel  uint8
	From, To Time
	Alarm    uint64
	Media    uint8
	Stream   uint8
	Storage  uint8
	Size     uint32 // bytes
}

// ResourceList is 0x1205, the answer to a 0x9205. A long list arrives fragmented, so
// the server has to have reassembled it before this can be decoded.
type ResourceList struct {
	Serial uint16
	Items  []Resource
}

const resourceSize = 28

func (p *ResourceList) Decode(body []byte) error {
	if len(body) < 6 {
		return ErrBodyLength
	}
	p.Serial = binary.BigEndian.Uint16(body)
	// Counted in 64 bits: int(count)*size wraps on a 32-bit platform.
	n := binary.BigEndian.Uint32(body[2:])
	if uint64(n)*resourceSize > uint64(len(body)-6) {
		return ErrBodyLength
	}
	count := int(n)
	p.Items = p.Items[:0]
	for i := range count {
		p.Items = append(p.Items, decodeResource(body[6+i*resourceSize:]))
	}
	return nil
}

func (p ResourceList) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, p.Serial)
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(p.Items)))
	for _, r := range p.Items {
		dst = appendResource(dst, r)
	}
	return dst
}

// FTPUpload is 0x9206: push a window off the card to an FTP server. The camera does
// the uploading, so the credentials are the FTP server's, not the platform's.
type FTPUpload struct {
	Host     string
	Port     uint16
	User     string
	Password string
	Path     string
	Channel  uint8
	From, To Time
	Alarm    uint64
	Media    uint8
	Stream   uint8
	Storage  uint8
	// When is the set of links the upload may use: UploadOverWiFi and the rest.
	When uint8
}

func (p FTPUpload) AppendBody(dst []byte) []byte {
	dst = appendSized(dst, p.Host)
	dst = binary.BigEndian.AppendUint16(dst, p.Port)
	dst = appendSized(dst, p.User)
	dst = appendSized(dst, p.Password)
	dst = appendSized(dst, p.Path)
	dst = append(dst, p.Channel)
	dst = p.From.AppendBCD(dst)
	dst = p.To.AppendBCD(dst)
	dst = binary.BigEndian.AppendUint64(dst, p.Alarm)
	return append(dst, p.Media, p.Stream, p.Storage, p.When)
}

func (p *FTPUpload) Decode(body []byte) error {
	var err error
	rest := body
	if p.Host, rest, err = decodeAddr(rest); err != nil || len(rest) < 2 {
		return ErrBodyLength
	}
	p.Port = binary.BigEndian.Uint16(rest)
	if p.User, rest, err = decodeAddr(rest[2:]); err != nil {
		return err
	}
	if p.Password, rest, err = decodeAddr(rest); err != nil {
		return err
	}
	if p.Path, rest, err = decodeAddr(rest); err != nil {
		return err
	}
	if len(rest) < 1+12+8+4 {
		return ErrBodyLength
	}
	p.Channel = rest[0]
	p.From, _ = DecodeTime(rest[1:])
	p.To, _ = DecodeTime(rest[7:])
	p.Alarm = binary.BigEndian.Uint64(rest[13:])
	p.Media, p.Stream, p.Storage, p.When = rest[21], rest[22], rest[23], rest[24]
	return nil
}

// FTPUploadDone is 0x1206: the camera says whether the upload it was told to do worked.
type FTPUploadDone struct {
	Serial uint16
	Result uint8 // 0 success, 1 failure
}

func (p *FTPUploadDone) Decode(body []byte) error {
	if len(body) < 3 {
		return ErrBodyLength
	}
	p.Serial = binary.BigEndian.Uint16(body)
	p.Result = body[2]
	return nil
}

func (p FTPUploadDone) AppendBody(dst []byte) []byte {
	return append(binary.BigEndian.AppendUint16(dst, p.Serial), p.Result)
}

// AVAttributes is 0x1003: what the camera can encode and how many channels it has.
type AVAttributes struct {
	AudioEncoding uint8
	AudioChannels uint8
	SampleRate    uint8
	SampleBits    uint8
	FrameLength   uint16
	HasOutput     uint8
	VideoEncoding uint8
	MaxAudioIn    uint8
	MaxVideoIn    uint8
}

func (p *AVAttributes) Decode(body []byte) error {
	if len(body) < 10 {
		return ErrBodyLength
	}
	p.AudioEncoding, p.AudioChannels = body[0], body[1]
	p.SampleRate, p.SampleBits = body[2], body[3]
	p.FrameLength = binary.BigEndian.Uint16(body[4:])
	p.HasOutput, p.VideoEncoding = body[6], body[7]
	p.MaxAudioIn, p.MaxVideoIn = body[8], body[9]
	return nil
}

func (p AVAttributes) AppendBody(dst []byte) []byte {
	dst = append(dst, p.AudioEncoding, p.AudioChannels, p.SampleRate, p.SampleBits)
	dst = binary.BigEndian.AppendUint16(dst, p.FrameLength)
	return append(dst, p.HasOutput, p.VideoEncoding, p.MaxAudioIn, p.MaxVideoIn)
}

// appendAddr writes the length-prefixed host and the two ports these messages share.
func appendAddr(dst []byte, host string, tcp, udp uint16) []byte {
	dst = appendSized(dst, host)
	dst = binary.BigEndian.AppendUint16(dst, tcp)
	return binary.BigEndian.AppendUint16(dst, udp)
}

func decodeAddr(body []byte) (string, []byte, error) {
	if len(body) < 1 {
		return "", nil, ErrBodyLength
	}
	n := int(body[0])
	if len(body) < 1+n {
		return "", nil, ErrBodyLength
	}
	return string(body[1 : 1+n]), body[1+n:], nil
}

// appendSized writes a string behind its one-byte length, which is how these messages
// carry every variable field.
func appendSized(dst []byte, s string) []byte {
	if len(s) > 255 {
		s = s[:255]
	}
	return append(append(dst, uint8(len(s))), s...)
}
