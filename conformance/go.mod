// This module exists only to check our implementation against the reference one. It is
// not part of the library and never ships with it: the library has no dependencies.
module github.com/assettrackhq/jt808/conformance

go 1.27.0

require (
	github.com/assettrackhq/jt808 v0.0.0-00010101000000-000000000000
	github.com/cuteLittleDevil/go-jt808/attachment v0.4.0
	github.com/cuteLittleDevil/go-jt808/protocol v1.18.0
	github.com/cuteLittleDevil/go-jt808/service v1.14.0
	github.com/cuteLittleDevil/go-jt808/shared v1.6.0
	github.com/cuteLittleDevil/go-jt808/terminal v1.3.0
)

require golang.org/x/text v0.26.0 // indirect

replace github.com/assettrackhq/jt808 => ../
