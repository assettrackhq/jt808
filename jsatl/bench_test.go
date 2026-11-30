// ABOUTME: What one active-safety alarm costs to read, on the path a camera raises them on.
// ABOUTME: Alarms are rare next to positions, but a fleet braking into a jam raises them all at once.
package jsatl

import "testing"

func BenchmarkAlarmDecode(b *testing.B) {
	out := sample(ExtDMS, DMSFatigue)
	out.Fatigue = 7
	data := out.AppendData(nil)
	var a Alarm

	b.ReportAllocs()
	for b.Loop() {
		if !a.Decode(ExtDMS, data) {
			b.Fatal("decode")
		}
	}
}

func BenchmarkAlarmEncode(b *testing.B) {
	a := sample(ExtADAS, ADASForwardCollision)
	buf := make([]byte, 0, 64)

	b.ReportAllocs()
	for b.Loop() {
		buf = a.AppendData(buf[:0])
	}
}

func BenchmarkAlarmNumber(b *testing.B) {
	s := sample(ExtDMS, DMSFatigue).Sign
	buf := make([]byte, 0, 32)

	b.ReportAllocs()
	for b.Loop() {
		buf = s.AppendNo(buf[:0])
	}
}
