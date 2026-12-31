package ui

import (
	"os"
	"testing"

	"github.com/mrkayhyun/gito/internal/gh/ghfake"
)

// TestMain lets this test binary act as a fake gh (see ghfake) for the pr
// screen tests.
func TestMain(m *testing.M) {
	ghfake.Main()
	code := m.Run()
	ghfake.Cleanup()
	os.Exit(code)
}
