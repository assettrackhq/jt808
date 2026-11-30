// ABOUTME: The reference library logs to the default logger; this keeps its noise out of the results.
// ABOUTME: Nothing else belongs here — a conformance run should print only what disagrees.
package conformance

import (
	"io"
	"log/slog"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}
