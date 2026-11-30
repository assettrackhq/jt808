// ABOUTME: Every message body encoded by both libraries and compared byte for byte.
// ABOUTME: Encoding is where a wrong offset hides: the device rejects it and says nothing about why.
package conformance

import (
	"bytes"
	"testing"

	ours "github.com/assettrackhq/jt808"
	theirs "github.com/cuteLittleDevil/go-jt808/protocol/model"
	"github.com/cuteLittleDevil/go-jt808/shared/consts"
)

// clock is one instant in both libraries' spellings of it.
var (
	clock     = ours.Time{Year: 26, Month: 9, Day: 19, Hour: 20, Minute: 30, Second: 15}
	clockText = "2026-09-19 20:30:15"
)

func same(t *testing.T, name string, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Errorf("%s encodes differently\n ours %x\ntheirs %x", name, got, want)
	}
}

func TestPlatformCommandsEncodeIdentically(t *testing.T) {
	same(t, "0x9101 live video",
		ours.LiveVideo{
			Host: "10.0.0.1", TCPPort: 1078, UDPPort: 1079,
			Channel: 2, Data: ours.VideoOnly, Stream: ours.SubStream,
		}.AppendBody(nil),
		(&theirs.P0x9101{
			ServerIPLen: 8, ServerIPAddr: "10.0.0.1", TcpPort: 1078, UdpPort: 1079,
			ChannelNo: 2, DataType: 1, StreamType: 1,
		}).Encode())

	same(t, "0x9102 live control",
		ours.LiveControl{Channel: 2, Command: 1, CloseBit: 3, Stream: 1}.AppendBody(nil),
		(&theirs.P0x9102{ChannelNo: 2, ControlCmd: 1, CloseAudioVideoData: 3, StreamType: 1}).Encode())

	same(t, "0x9201 playback",
		ours.Playback{
			Host: "10.0.0.1", TCPPort: 1078, UDPPort: 1079, Channel: 2,
			Media: 1, Stream: 1, Storage: 2, Way: 3, Speed: 4, From: clock, To: clock,
		}.AppendBody(nil),
		(&theirs.P0x9201{
			ServerIPLen: 8, ServerIPAddr: "10.0.0.1", TcpPort: 1078, UdpPort: 1079,
			ChannelNo: 2, MediaType: 1, StreamType: 1, MemoryType: 2, PlaybackWay: 3,
			PlaySpeed: 4, StartTime: clockText, EndTime: clockText,
		}).Encode())

	same(t, "0x9205 query resources",
		ours.QueryResources{
			Channel: 2, From: clock, To: clock, Alarm: 0x0102030405060708,
			Media: 1, Stream: 1, Storage: 2,
		}.AppendBody(nil),
		(&theirs.P0x9205{
			ChannelNo: 2, StartTime: clockText, EndTime: clockText, AlarmFlag: 0x0102030405060708,
			MediaType: 1, StreamType: 1, StorageType: 2,
		}).Encode())

	same(t, "0x9206 ftp upload",
		ours.FTPUpload{
			Host: "ftp.example.com", Port: 21, User: "camera", Password: "secret", Path: "/clips",
			Channel: 2, From: clock, To: clock, Alarm: 7, Media: 1, Stream: 1, Storage: 2, When: 3,
		}.AppendBody(nil),
		(&theirs.P0x9206{
			FTPAddrLen: 15, FTPAddr: "ftp.example.com", Port: 21,
			UsernameLen: 6, Username: "camera", PasswordLen: 6, Password: "secret",
			FileUploadPathLen: 6, FileUploadPath: "/clips",
			ChannelNo: 2, StartTime: clockText, EndTime: clockText, AlarmFlag: 7,
			MediaType: 1, StreamType: 1, MemoryPosition: 2, TaskExecuteCondition: 3,
		}).Encode())
}

func TestRepliesAndRegistrationEncodeIdentically(t *testing.T) {
	same(t, "0x8001 platform reply",
		ours.GeneralReply{Serial: 0x1234, ID: ours.MsgLocation, Result: ours.ResultOK}.AppendBody(nil),
		(&theirs.P0x8001{RespondSerialNumber: 0x1234, RespondID: 0x0200, Result: 0}).Encode())

	same(t, "0x0001 terminal reply",
		ours.GeneralReply{Serial: 0x1234, ID: ours.MsgLiveVideo, Result: 1}.AppendBody(nil),
		(&theirs.T0x0001{SerialNumber: 0x1234, ID: 0x9101, Result: 1}).Encode())

	same(t, "0x8100 register reply",
		ours.RegisterReply{Serial: 7, Result: ours.RegisterOK, Code: "letmein"}.AppendBody(nil),
		(&theirs.P0x8100{RespondSerialNumber: 7, Result: 0, AuthCode: "letmein"}).Encode())

	for _, v := range []struct {
		name    string
		ours    ours.Version
		theirs  consts.ProtocolVersionType
		auth    []byte
		authRef []byte
	}{
		{name: "2013", ours: ours.V2013, theirs: consts.JT808Protocol2013},
		{name: "2019", ours: ours.V2019, theirs: consts.JT808Protocol2019},
	} {
		t.Run(v.name, func(t *testing.T) {
			same(t, "0x0100 register",
				ours.Register{
					Province: 31, City: 100, Manufacturer: "BSJ", Model: "JC400",
					TerminalID: "1234567", PlateColour: 1, Plate: []byte("A12345"),
				}.AppendBody(nil, v.ours),
				(&theirs.T0x0100{
					Version: v.theirs, ProvinceID: 31, CityID: 100, ManufacturerID: "BSJ",
					TerminalModel: "JC400", TerminalID: "1234567", PlateColor: 1,
					LicensePlateNumber: "A12345",
				}).Encode())

			same(t, "0x0102 auth",
				ours.Auth{Code: "letmein", IMEI: "869951030000001", Software: "1.2.3"}.
					AppendBody(nil, v.ours),
				(&theirs.T0x0102{
					Version: v.theirs, AuthCodeLen: 7, AuthCode: "letmein",
					TerminalIMEI: "869951030000001", SoftwareVersion: "1.2.3",
				}).Encode())
		})
	}
}

func TestVideoAnswersEncodeIdentically(t *testing.T) {
	same(t, "0x1003 av attributes",
		ours.AVAttributes{
			AudioEncoding: 6, AudioChannels: 1, SampleRate: 2, SampleBits: 1,
			FrameLength: 320, HasOutput: 1, VideoEncoding: 98, MaxAudioIn: 1, MaxVideoIn: 4,
		}.AppendBody(nil),
		(&theirs.T0x1003{
			EnterAudioEncoding: 6, EnterAudioChannelsNumber: 1, EnterAudioSampleRate: 2,
			EnterAudioSampleDigits: 1, AudioFrameLength: 320, HasSupportedAudioOutput: 1,
			VideoEncoding: 98, TerminalSupportedMaxNumberOfAudioPhysicalChannels: 1,
			TerminalSupportedMaxNumberOfVideoPhysicalChannels: 4,
		}).Encode())

	same(t, "0x1205 resource list",
		ours.ResourceList{
			Serial: 9,
			Items: []ours.Resource{{
				Channel: 1, From: clock, To: clock, Alarm: 5,
				Media: 2, Stream: 1, Storage: 1, Size: 7_340_032,
			}},
		}.AppendBody(nil),
		(&theirs.T0x1205{
			SerialNumber: 9, AudioVideoResourceTotal: 1,
			AudioVideoResourceList: []theirs.T0x1205AudioVideoResource{{
				ChannelNo: 1, StartTime: clockText, EndTime: clockText, AlarmFlag: 5,
				AudioVideoResourceType: 2, StreamType: 1, MemoryType: 1, FileSizeByte: 7_340_032,
			}},
		}).Encode())

	same(t, "0x1206 ftp upload done",
		ours.FTPUploadDone{Serial: 9, Result: 1}.AppendBody(nil),
		(&theirs.T0x1206{RespondSerialNumber: 9, Result: 1}).Encode())
}
