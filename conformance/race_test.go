//go:build !race

// ABOUTME: Whether the race detector is on, so the one test that trips a defect in theirs can step aside.
// ABOUTME: Split in two files because a build tag is the only way to ask the question.
package conformance

const raceEnabled = false
