// Package jt808 implements the Chinese vehicle-terminal protocol JT/T 808 and the
// video extensions of JT/T 1078, as data: framing, headers, and the message bodies.
//
// Nothing here opens a socket. Subpackage server runs the platform side of the
// instruction channel, terminal runs the device side, attach runs the active-safety
// attachment channel, jsatl carries the T/JSATL12 alarm extensions, and streamax the
// bus-dispatch dialect Streamax terminals speak.
//
// # Ownership of bytes
//
// Decoding never copies. A decoded message's Body, and every []byte field reached
// through it, alias the buffer the frame was read into, and stay valid only until the
// next read on that connection. Keep anything you need past that point by copying it.
// The reverse holds for encoding: every Append* function writes into the caller's
// slice and allocates only when it has to grow.
//
// # Versions
//
// The 2011, 2013 and 2019 editions differ in the header — 2019 carries a version byte
// and a ten-byte terminal number where the older ones carry six. A decoded header
// remembers which it was, so a reply goes back in the dialect the device speaks.
package jt808
