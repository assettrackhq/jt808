// Package streamax implements Streamax's bus-business extension to JT/T 808: the dialect
// a city-bus terminal speaks on top of the standard, carrying rosters and dispatch
// orders, stop arrivals, passenger counts, attendance, violations and device faults.
//
// It is a vendor dialect, not a national standard. Streamax publishes it as
// 锐明808公交业务扩展协议 — the bus-business extension — and the layout here follows the
// only open implementation of it, the MIT-licensed C# library
// github.com/lishewen/Streamax.Protocol, checked field by field against the captured
// frames that library ships. Twelve of those captures pass both their checksum and their
// declared length; those twelve are the test fixtures, and every field this package names
// in them is asserted.
//
// # Choosing the dialect per device
//
// Four of the location additions the dialect defines — 0x14, 0x15, 0x16, 0x17 — are ids
// JT/T 1078 already spends on video faults, and two of the four carry the same width in
// both readings:
//
//	0x14  1078: video fault word, uint32   dialect: video alarm word, uint32   same length
//	0x15  1078: channels with no signal    dialect: driving exception and fatigue, 2 bytes
//	0x16  1078: channels obstructed        dialect: route code, uint32          same length
//	0x17  1078: storage faults, uint16     dialect: service type, uint8
//
// Nothing here is wired into the root package's decoder for that reason. A caller reads
// these items through Route, Service, VideoAlarm, Exception and SpeedLimit, and only for
// terminals it knows are running bus-dispatch firmware. The accessors insist on the width
// the dialect fixes each item at, which tells 0x15 and 0x17 apart from their 1078
// namesakes but cannot tell 0x14 or 0x16 apart from theirs.
//
// # Text
//
// Text is GBK, as in the rest of the standard, and is kept as the bytes that arrived —
// this package brings no encoding tables. Most of it is NUL-terminated, which is safe to
// scan for: no byte of a GBK sequence is zero. Three bodies instead carry a string with
// no length and no terminator before a fixed tail, so its width is whatever is left over
// once the tail is measured from the end of the body.
//
// # Clocks
//
// An unreadable BCD clock decodes as the zero jt808.Time rather than failing the body, as
// in the root package's own extensions; jt808.Time.IsZero reports it.
package streamax
