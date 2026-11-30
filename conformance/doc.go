// Package conformance checks this library against the implementation it replaced,
// cuteLittleDevil/go-jt808, which is MIT-licensed and has been run against real
// hardware for years.
//
// It is a module of its own so the library itself keeps no dependencies. Nothing here
// ships: `go test ./...` in the library does not reach it, and running it needs the
// reference in the module cache.
//
// Three kinds of check:
//
//   - the same message encoded by both, compared byte for byte;
//   - a message encoded by one and decoded by the other, compared field for field;
//   - both servers driven by the other's terminal over a real socket.
//
// Where the two disagree, the disagreement is written down in the test with which one
// the standard sides with.
package conformance
