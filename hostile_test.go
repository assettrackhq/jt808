// ABOUTME: Decoders given counts and dates that no device would send, which must fail instead of allocating or lying.
// ABOUTME: Each case is a few bytes that claim a great deal.
package jt808

import (
	"testing"
	"time"
)

func TestABatchCountLargerThanItsBodyIsRefusedBeforeAnythingIsAllocated(t *testing.T) {
	var b Batch
	if err := b.Decode([]byte{0xFF, 0xFF, 0}); err != ErrBodyLength {
		t.Fatalf("decode: %v", err)
	}
	if cap(b.Items) != 0 {
		t.Fatalf("%d items allocated for a three-byte body", cap(b.Items))
	}
}

func TestAResourceCountLargerThanItsBodyIsRefused(t *testing.T) {
	var l ResourceList
	if err := l.Decode([]byte{0, 1, 0xFF, 0xFF, 0xFF, 0xFF}); err != ErrBodyLength {
		t.Fatalf("resource list: %v", err)
	}
	var a AOVList
	if err := a.Decode([]byte{0, 1, 0xFF, 0xFF, 0xFF, 0xFF, 0, 0, 0, 0}); err != ErrBodyLength {
		t.Fatalf("aov list: %v", err)
	}
	// resources fit exactly, then the event count claims more than is left
	body := append([]byte{0, 1, 0, 0, 0, 0}, 0xFF, 0xFF, 0xFF, 0xFF)
	if err := a.Decode(body); err != ErrBodyLength {
		t.Fatalf("aov events: %v", err)
	}
}

func TestAClockThatIsNotADateIsNotAnInstant(t *testing.T) {
	bad := []Time{
		{Year: 24, Month: 2, Day: 31},
		{Year: 23, Month: 2, Day: 29}, // 2023 is not a leap year
		{Year: 24, Month: 4, Day: 31},
		{Year: 24, Month: 13, Day: 1},
		{Year: 24, Month: 1, Day: 1, Hour: 99},
		{Year: 24, Month: 1, Day: 1, Hour: 24},
		{Year: 24, Month: 1, Day: 1, Minute: 60},
		{Year: 24, Month: 1, Day: 1, Second: 60},
	}
	for _, c := range bad {
		if got := c.In(time.UTC); !got.IsZero() {
			t.Errorf("%+v became %v", c, got)
		}
	}
	good := Time{Year: 24, Month: 2, Day: 29, Hour: 23, Minute: 59, Second: 59}
	want := time.Date(2024, 2, 29, 23, 59, 59, 0, time.UTC)
	if got := good.In(time.UTC); !got.Equal(want) {
		t.Fatalf("a leap day read as %v", got)
	}
}
