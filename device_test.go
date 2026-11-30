// ABOUTME: The device commands byte for byte: settings, control, text, a photo and the PTZ family.
// ABOUTME: A command encoded a byte out is not a bug the platform sees — it is a camera that ignores it.
package jt808

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestParametersSurviveARoundTrip(t *testing.T) {
	want := SetParameters{Params: []Param{
		WordParam(ParamHeartbeat, 30),
		StringParam(ParamMainServer, "gw.example.com"),
		ByteParam(ParamSpeedLimit, 90),
		DWordParam(ParamTCPRetries, 3),
	}}
	body := want.AppendBody(nil)

	// One count byte, then id, length and value for each: 1 + (4+1+2) + (4+1+14) + (4+1+1) + (4+1+4).
	if len(body) != 1+7+19+6+9 {
		t.Fatalf("body is %d bytes: %s", len(body), hex.EncodeToString(body))
	}

	var got SetParameters
	if err := got.Decode(body); err != nil {
		t.Fatal(err)
	}
	if len(got.Params) != len(want.Params) {
		t.Fatalf("read back %d parameters", len(got.Params))
	}
	for i, p := range got.Params {
		if p.ID != want.Params[i].ID || !bytes.Equal(p.Value, want.Params[i].Value) {
			t.Fatalf("parameter %d came back as %04x %x", i, p.ID, p.Value)
		}
	}
}

func TestAParameterListAnswersTheSerialItWasAskedOn(t *testing.T) {
	body := ParameterList{
		Serial: 0x2A2B,
		Params: []Param{WordParam(ParamHeartbeat, 60)},
	}.AppendBody(nil)

	var got ParameterList
	if err := got.Decode(body); err != nil {
		t.Fatal(err)
	}
	if got.Serial != 0x2A2B {
		t.Fatalf("serial came back as %04x", got.Serial)
	}
	if len(got.Params) != 1 || got.Params[0].ID != ParamHeartbeat {
		t.Fatalf("parameters: %+v", got.Params)
	}
}

func TestQueryingSomeParametersListsTheIdsAsked(t *testing.T) {
	body := QuerySomeParameters{IDs: []uint32{ParamHeartbeat, ParamSpeedLimit}}.AppendBody(nil)
	want := "02" + "00000001" + "00000055"
	if hex.EncodeToString(body) != want {
		t.Fatalf("body is %s, want %s", hex.EncodeToString(body), want)
	}
}

func TestControlCarriesAnArgumentOnlyWhereTheStandardReadsOne(t *testing.T) {
	reboot := Control{Command: ControlReset, Argument: "ignored"}.AppendBody(nil)
	if len(reboot) != 1 || reboot[0] != ControlReset {
		t.Fatalf("a reset is one byte, got %x", reboot)
	}

	upgrade := Control{Command: ControlUpgrade, Argument: "https://ota/1.2.3"}.AppendBody(nil)
	var got Control
	if err := got.Decode(upgrade); err != nil {
		t.Fatal(err)
	}
	if got.Command != ControlUpgrade || got.Argument != "https://ota/1.2.3" {
		t.Fatalf("upgrade came back as %+v", got)
	}
}

func TestATextMessageCarriesTheKindByteOnlyOn2019(t *testing.T) {
	text := []byte("Pull over at the next stop")

	old := TextMessage{Flags: TextDisplay | TextSpeak, Text: text}.AppendBody(nil)
	if len(old) != 1+len(text) {
		t.Fatalf("2013 body is %d bytes", len(old))
	}

	new2019 := TextMessage{Flags: TextUrgent, Kind: 1, Text: text, Version: V2019}.AppendBody(nil)
	if len(new2019) != 2+len(text) {
		t.Fatalf("2019 body is %d bytes", len(new2019))
	}
	got := TextMessage{Version: V2019}
	if err := got.Decode(new2019); err != nil {
		t.Fatal(err)
	}
	if got.Flags != TextUrgent || got.Kind != 1 || !bytes.Equal(got.Text, text) {
		t.Fatalf("message came back as %+v", got)
	}
}

func TestAShootOrderAndItsAnswer(t *testing.T) {
	order := CameraShoot{
		Channel: 1, Shots: 1, IntervalS: 0, Save: 0,
		Resolution: Res640x480, Quality: 5,
	}.AppendBody(nil)
	if len(order) != 12 {
		t.Fatalf("a shoot order is twelve bytes, got %d", len(order))
	}
	var back CameraShoot
	if err := back.Decode(order); err != nil {
		t.Fatal(err)
	}
	if back.Channel != 1 || back.Shots != 1 || back.Resolution != Res640x480 {
		t.Fatalf("order came back as %+v", back)
	}

	reply := ShootReply{Serial: 7, Result: 0, IDs: []uint32{0x11223344, 5}}.AppendBody(nil)
	var got ShootReply
	if err := got.Decode(reply); err != nil {
		t.Fatal(err)
	}
	if got.Serial != 7 || len(got.IDs) != 2 || got.IDs[0] != 0x11223344 {
		t.Fatalf("reply came back as %+v", got)
	}

	// A camera that refused reports no files, and the list must not be read anyway.
	busy := ShootReply{Serial: 8, Result: 1}.AppendBody(nil)
	if err := got.Decode(busy); err != nil {
		t.Fatal(err)
	}
	if got.Result != 1 || len(got.IDs) != 0 {
		t.Fatalf("a refusal came back as %+v", got)
	}
}

func TestAPhotoArrivesWithThePositionItWasTakenAt(t *testing.T) {
	want := Multimedia{
		ID: 42, Kind: 0, Format: 0, Event: MediaEventManual, Channel: 2,
		Position: Location{
			Status: statusFix, Lat: 59329300, Lon: 18068600, Speed: 0,
			Time: Time{Year: 26, Month: 9, Day: 19, Hour: 21, Minute: 14},
		},
		Data: []byte{0xFF, 0xD8, 0xFF, 0xE0},
	}
	body := want.AppendBody(nil)

	var got Multimedia
	if err := got.Decode(body); err != nil {
		t.Fatal(err)
	}
	if got.ID != 42 || got.Channel != 2 || got.Event != MediaEventManual {
		t.Fatalf("header of the file came back as %+v", got)
	}
	if lat, lon := got.Position.Degrees(); lat != 59.3293 || lon != 18.0686 {
		t.Fatalf("position came back as %f %f", lat, lon)
	}
	if !bytes.Equal(got.Data, want.Data) {
		t.Fatalf("file came back as %x", got.Data)
	}
	if got.Extension() != ".jpg" {
		t.Fatalf("a JPEG was named %s", got.Extension())
	}
}

func TestAMultimediaAcknowledgementIsFourBytesWhenNothingIsMissing(t *testing.T) {
	body := MultimediaReply{ID: 42}.AppendBody(nil)
	if len(body) != 4 {
		t.Fatalf("acknowledgement is %d bytes", len(body))
	}
	var got MultimediaReply
	if err := got.Decode(MultimediaReply{ID: 42, Retries: []uint16{2, 5}}.AppendBody(nil)); err != nil {
		t.Fatal(err)
	}
	if got.ID != 42 || len(got.Retries) != 2 || got.Retries[1] != 5 {
		t.Fatalf("retries came back as %+v", got)
	}
}

func TestPTZRotationCarriesASpeedAndTheOthersDoNot(t *testing.T) {
	rotate := PTZ{Command: MsgPTZRotate, Channel: 1, Action: PTZLeft, Speed: 128}.AppendBody(nil)
	if hex.EncodeToString(rotate) != "010380" {
		t.Fatalf("rotation is %s", hex.EncodeToString(rotate))
	}
	wiper := PTZ{Command: MsgPTZWiper, Channel: 1, Action: PTZOn, Speed: 128}.AppendBody(nil)
	if hex.EncodeToString(wiper) != "0101" {
		t.Fatalf("wiper is %s", hex.EncodeToString(wiper))
	}

	var got PTZ
	if err := got.Decode(rotate); err != nil {
		t.Fatal(err)
	}
	if got.Channel != 1 || got.Action != PTZLeft || got.Speed != 128 {
		t.Fatalf("rotation came back as %+v", got)
	}
}

func TestTheStreamTypesAreTheOnesTheStandardNumbers(t *testing.T) {
	// 2 and 3 are the two halves of talking to a cab, not an audio-only stream: a
	// platform that sends 2 expecting audio opens an intercom session instead.
	if TwoWayTalk != 2 || ListenIn != 3 || Broadcast != 4 {
		t.Fatalf("stream types drifted: talk %d, listen %d, broadcast %d",
			TwoWayTalk, ListenIn, Broadcast)
	}
	if CloseTalk != 4 {
		t.Fatalf("closing a talk is command %d", CloseTalk)
	}
}
