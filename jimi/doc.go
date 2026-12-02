// Package jimi implements Jimi IoT's (Concox) extension to JT/T 808: the one location
// addition its JC-series dash cameras add to a 0x0200 report, carrying how the report
// got here, the state of the battery and the supply, a list of device status items, and
// the driver-behaviour and ADAS alarms the standard has no code for.
//
// It is a vendor dialect, not a national standard. Everything above the envelope is
// ordinary JT/T 808, and the video path is ordinary JT/T 1078, so only this addition is
// specific to the vendor.
//
// # Models
//
// JC181, JC182, JC371, JC450 and JC451 speak it; Speaks reports whether a model name is
// one of them. JC400 and JC261 are not in this family at all — they speak GT06, whose
// envelope shares nothing with 808, so no part of this package applies to them.
//
// # Provenance
//
// The layout here was read from Traccar's Jt808ProtocolDecoder
// (github.com/traccar/traccar, Apache-2.0), which is the only open implementation of the
// addition. No code from it is included. Traccar is a platform rather than a spec: it
// reads the fields it has use for, in the order a device sends them, so what is here is
// a field list confirmed to work against real devices and not a published layout.
//
// Nothing in this package is checked against a captured frame — no JC capture was
// available. Its tests assert the layout against bodies built by hand from that reading,
// which proves the code reads what it claims to read and proves nothing about the wire.
// Two readings are doubtful enough to name:
//
//   - Sub-type 0x2005 item 0x0004 means charging when its byte is zero, while 0x2003
//     means charging when its byte is one. The inversion is Traccar's and is
//     **unconfirmed**; Charging on Device is reported as Traccar reads it.
//   - Several driving behaviours carry two alarm codes each, one in 0x0400–0x040C and
//     one in 0x0412–0x0417. Traccar maps both to the same event. What separates them is
//     **unconfirmed** — most likely which subsystem raised it, the behaviour model or
//     ADAS — so both are named and neither is preferred.
//
// # Choosing the dialect per device
//
// The addition is 0xE8, an id the standard leaves to the manufacturer, so nothing here is
// wired into the root package's decoder: a caller reads these items for terminals it
// already knows are JC-series, as with the sibling streamax package. Unlike that dialect,
// the id collides with nothing in JT/T 1078, so a wrong guess costs a missing item rather
// than a misread one.
package jimi
