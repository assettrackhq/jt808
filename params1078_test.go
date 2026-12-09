package jt808

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestTheAVSettingsSitAtTheirTableOffsets(t *testing.T) {
	s := AVSettings{
		Live:     StreamSettings{Mode: EncodeVBR, Resolution: ResolutionCIF, KeyFrame: 25, FPS: 15, Kbps: 512},
		Store:    StreamSettings{Mode: EncodeCBR, Resolution: Resolution1080P, KeyFrame: 50, FPS: 25, Kbps: 4096},
		OSD:      OSDDateTime | OSDPlate | OSDGNSSSpeed,
		AudioOut: true,
	}
	p := s.Param()
	const want = "010100190f00000200" + "000600321900001000" + "0023" + "01"
	if p.ID != ParamAVSettings || hex.EncodeToString(p.Value) != want {
		t.Fatalf("wrote %x as %s", p.ID, hex.EncodeToString(p.Value))
	}
	var back AVSettings
	if err := back.Decode(p.Value); err != nil || back != s {
		t.Fatalf("read %+v, %v", back, err)
	}
	if err := back.Decode(p.Value[:20]); err == nil {
		t.Fatal("a short value was read")
	}
}

func TestTheChannelListCountsEachKindAheadOfTheRows(t *testing.T) {
	l := ChannelList{Items: []Channel{
		{Physical: 1, Logical: 1, Kind: ChannelKindAV},
		{Physical: 2, Logical: 2, Kind: ChannelKindVideo, PTZ: true},
		{Physical: 3, Logical: 3, Kind: ChannelKindVideo},
		{Physical: 4, Logical: 36, Kind: ChannelKindAudio},
	}}
	p := l.Param()
	const want = "010102" + "01010000" + "02020201" + "03030200" + "04240100"
	if hex.EncodeToString(p.Value) != want {
		t.Fatalf("wrote %s", hex.EncodeToString(p.Value))
	}
	var back ChannelList
	if err := back.Decode(p.Value); err != nil || len(back.Items) != 4 || back.Items[1] != l.Items[1] {
		t.Fatalf("read %+v, %v", back, err)
	}
	if err := back.Decode(p.Value[:len(p.Value)-1]); err == nil {
		t.Fatal("a row cut short was read")
	}
}

func TestTheOtherVideoSettingsRoundTrip(t *testing.T) {
	cv := ChannelVideoList{Items: []ChannelVideo{{
		Channel: 2,
		Live:    StreamSettings{Resolution: ResolutionD1, KeyFrame: 10, FPS: 10, Kbps: 256},
		Store:   StreamSettings{Resolution: Resolution720P, KeyFrame: 25, FPS: 25, Kbps: 2048},
		OSD:     OSDChannel,
	}}}
	var cvBack ChannelVideoList
	if v := cv.Param().Value; len(v) != 22 || cvBack.Decode(v) != nil || cvBack.Items[0] != cv.Items[0] {
		t.Fatalf("channel video: %x read as %+v", v, cvBack)
	}

	rec := SpecialRecording{Percent: 20, Minutes: 5, LeadMinutes: 1}
	var recBack SpecialRecording
	if v := rec.Param().Value; !bytes.Equal(v, []byte{20, 5, 1}) || recBack.Decode(v) != nil || recBack != rec {
		t.Fatalf("special recording: %x", v)
	}

	ia := ImageAnalysis{Passengers: 45, Fatigue: 3}
	var iaBack ImageAnalysis
	if v := ia.Param().Value; !bytes.Equal(v, []byte{45, 3}) || iaBack.Decode(v) != nil || iaBack != ia {
		t.Fatalf("image analysis: %x", v)
	}
}

func TestTheSleepWakePeriodsTravelAsBCD(t *testing.T) {
	s := SleepWake{
		Mode: WakeOnCondition | WakeOnTimer, Wake: WakeOnCollision, Days: 0b0011111, Enabled: 0b0001,
		Periods: [4]WakePeriod{{FromHour: 7, FromMinute: 30, ToHour: 18, ToMinute: 45}},
	}
	p := s.Param()
	const want = "03021f01" + "07301845" + "00000000" + "00000000" + "00000000"
	if hex.EncodeToString(p.Value) != want {
		t.Fatalf("wrote %s", hex.EncodeToString(p.Value))
	}
	var back SleepWake
	if err := back.Decode(p.Value); err != nil || back != s {
		t.Fatalf("read %+v, %v", back, err)
	}
	bad := bytes.Clone(p.Value)
	bad[5] = 0x7a
	if err := back.Decode(bad); err == nil {
		t.Fatal("a minute of 7a was read")
	}
}

func TestTheDrivingBehaviourExampleReads(t *testing.T) {
	frame := mustHex(t, "7E02000020123456789012000100000000000000010165EC1506BE208000000258005A26051817342818020000077E")
	packet, err := Unescape(nil, frame)
	if err != nil {
		t.Fatal(err)
	}
	var m Message
	if err := m.Decode(packet); err != nil {
		t.Fatal(err)
	}
	var l Location
	if err := l.Decode(m.Body); err != nil {
		t.Fatal(err)
	}
	v, ok := l.Addition(AddDrivingBehavior)
	if !ok || !bytes.Equal(v, []byte{0, 0}) {
		t.Fatalf("addition 0x18: %x, %v", v, ok)
	}
}
