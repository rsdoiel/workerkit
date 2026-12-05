package frob

import "testing"

func TestVersion(t *testing.T) {
	if Version == "" {
		t.Error("no version")
	}
}
