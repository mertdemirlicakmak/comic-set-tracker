// Database-backed tests for the whole application live in this package.
//
// They are `package server_test`, in internal/server, on purpose. Go compiles
// `package server` and `package server_test` in one directory into a single
// test binary, so the entire suite shares ONE Postgres container — and it
// forces the tests through the exported surface (server.New plus the generated
// Connect clients), which is the surface the milestone-8 Python repo will
// drive. Store-level SQL tests live here too: one container is worth more than
// package purity.
package server_test

import (
	"os"
	"testing"

	"github.com/mertdemirlicakmak/comic-set-tracker/internal/dbtest"
)

func TestMain(m *testing.M) {
	code := m.Run()
	// Not a t.Cleanup and not a defer: os.Exit skips both, and the container
	// has to die even when the suite fails.
	dbtest.Shutdown()
	os.Exit(code)
}
