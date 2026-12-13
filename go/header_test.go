package ferogram

import (
	"bytes"
	"os"
	"testing"
)

// The module carries its own copy of ferogram.h. Inside the repository it must match the original.
func TestBundledHeaderMatchesRepository(t *testing.T) {
	orig, err := os.ReadFile("../include/ferogram.h")
	if err != nil {
		t.Skip("not inside the ferogram repository")
	}
	mine, err := os.ReadFile("include/ferogram.h")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(orig, mine) {
		t.Fatal("include/ferogram.h is out of date; run scripts/sync_header.sh")
	}
}
