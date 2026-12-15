package workerkit

import "testing"

func TestLines(t *testing.T) {
	if got := Lines([]string{"a", "b"}); got != "a\nb\n" {
		t.Errorf("Lines = %q", got)
	}
	if got := Lines(nil); got != "" {
		t.Errorf("Lines(nil) = %q", got)
	}
}

func TestDash(t *testing.T) {
	for in, want := range map[string]string{"": "-", "x": "x"} {
		if got := Dash(in); got != want {
			t.Errorf("Dash(%q) = %q, want %q", in, got, want)
		}
	}
}
