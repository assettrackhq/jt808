// ABOUTME: One upload session and the files in it, assembled by offset rather than by arrival order.
// ABOUTME: Each file is one allocation of its declared size; a packet is copied into place and forgotten.
package attach

import (
	"cmp"
	"errors"
	"slices"

	"github.com/assettrackhq/jt808/jsatl"
)

// Upload is what one camera sent in one connection: the alarm it belongs to and its
// files. It is handed to the callbacks and must not be used after OnDone returns.
type Upload struct {
	// Ident is the terminal number from the message header.
	Ident string
	// Terminal and AlarmID are what the camera echoed back from the 0x9208 it was
	// asked with. AlarmID is the platform's own name for the alarm.
	Terminal string
	AlarmID  string
	Sign     jsatl.Sign
	// Declared is the file list the camera opened the session with.
	Declared []jsatl.FileEntry

	// Data is the application's own handle on this upload. Every callback for one
	// connection runs on that connection's goroutine, so it needs no lock.
	Data any

	files []*File
	index map[string]*File

	limits limits
	// total is what every file's buffer holds together.
	total uint64
}

// limits are what one upload may not exceed, whatever the camera declares or sends.
type limits struct {
	file  uint32
	files int
	bytes uint64
	runs  int
}

var errLimit = errors.New("attach: past a configured limit")

// Files are the files that have had at least one byte arrive.
func (u *Upload) Files() []*File { return u.files }

// File is one photo or clip. Data is the assembled file, and holes in it are listed
// by Missing: a camera that dropped the last packet still sends the rest, and half a
// clip of a collision is still evidence.
type File struct {
	Name string
	Type uint8
	Size uint32
	Data []byte

	covered []jsatl.Segment // merged, sorted
	got     uint32
	up      *Upload
	// promised is the size the camera declared, zero when it never did; Size also
	// grows with what arrives, so it cannot say what was promised.
	promised uint32
}

// Complete reports whether every byte the camera promised has arrived.
func (f *File) Complete() bool { return f.Size > 0 && f.got == f.Size }

// Missing lists the runs that never turned up, which is what a 0x9212 asks for again.
func (f *File) Missing() []jsatl.Segment {
	if f.Complete() {
		return nil
	}
	var out []jsatl.Segment
	at := uint32(0)
	for _, c := range f.covered {
		if c.Offset > at {
			out = append(out, jsatl.Segment{Offset: at, Length: c.Offset - at})
		}
		at = c.Offset + c.Length
	}
	if at < f.Size {
		out = append(out, jsatl.Segment{Offset: at, Length: f.Size - at})
	}
	return out
}

// file finds or starts a file. size may be zero when the camera never declared one,
// in which case the buffer grows as packets arrive. It refuses what would pass the
// upload's limits, because the size comes off the wire and the buffer is allocated up front.
func (u *Upload) file(name string, kind uint8, size uint32) (*File, error) {
	if f, ok := u.index[name]; ok {
		if f.Size == 0 && size > 0 {
			if err := f.grow(size); err != nil {
				return nil, err
			}
			f.Size, f.promised = size, size
		}
		if kind != 0 {
			f.Type = kind
		}
		return f, nil
	}
	if len(u.files) >= u.limits.files {
		return nil, errLimit
	}
	if size == 0 {
		// The 0x1210 already said how big this is; believe it over silence.
		for _, d := range u.Declared {
			if d.Name == name {
				size = d.Size
				break
			}
		}
	}
	f := &File{Name: name, Type: kind, Size: size, promised: size, up: u}
	if err := f.grow(size); err != nil {
		return nil, err
	}
	if u.index == nil {
		u.index = map[string]*File{}
	}
	u.index[name] = f
	u.files = append(u.files, f)
	return f, nil
}

func (f *File) grow(size uint32) error {
	have := uint64(len(f.Data))
	if have >= uint64(size) {
		return nil
	}
	u := f.up
	if size > u.limits.file || u.total+uint64(size)-have > u.limits.bytes {
		return errLimit
	}
	data := make([]byte, size)
	copy(data, f.Data)
	f.Data = data
	u.total += uint64(size) - have
	return nil
}

// write copies one packet into place and records that the run arrived. A packet that
// would end past the file limit, or past the size the camera declared, is refused
// untouched; the sum is taken in 64 bits because the offset is the camera's.
func (f *File) write(offset uint32, data []byte) error {
	end := uint64(offset) + uint64(len(data))
	limit := uint64(f.up.limits.file)
	if f.promised > 0 && uint64(f.promised) < limit {
		limit = uint64(f.promised)
	}
	if end > limit {
		return errLimit
	}
	if err := f.grow(uint32(end)); err != nil {
		return err
	}
	if f.Size < uint32(end) {
		f.Size = uint32(end)
	}
	copy(f.Data[offset:], data)
	return f.cover(jsatl.Segment{Offset: offset, Length: uint32(len(data))})
}

// cover merges a run into the coverage list. Packets arrive in order almost always,
// so the merged list stays one entry long and the sort costs nothing; out of order it
// still comes out right, which is the case that matters.
func (f *File) cover(s jsatl.Segment) error {
	if s.Length == 0 {
		return nil
	}
	f.covered = append(f.covered, s)
	slices.SortFunc(f.covered, func(a, b jsatl.Segment) int {
		return cmp.Compare(a.Offset, b.Offset)
	})

	out := f.covered[:0]
	for _, c := range f.covered {
		if n := len(out); n > 0 && c.Offset <= out[n-1].Offset+out[n-1].Length {
			if end := c.Offset + c.Length; end > out[n-1].Offset+out[n-1].Length {
				out[n-1].Length = end - out[n-1].Offset
			}
			continue
		}
		out = append(out, c)
	}
	f.covered = out

	f.got = 0
	for _, c := range f.covered {
		f.got += c.Length
	}
	if len(f.covered) > f.up.limits.runs {
		return errLimit
	}
	return nil
}
