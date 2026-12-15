package todo

import "testing"

func TestUnifiedDiff(t *testing.T) {
	tests := []struct {
		name, a, b, want string
	}{
		{"same", "a\nb\n", "a\nb\n", ""},
		{"change in the middle", "1\n2\n3\n4\n5\n6\n7\n", "1\n2\n3\nX\n5\n6\n7\n",
			"--- TODO.md\n+++ TODO.md (after sync)\n@@ -1,7 +1,7 @@\n 1\n 2\n 3\n-4\n+X\n 5\n 6\n 7\n"},
		{"added at the end", "a\n", "a\nb\nc\n",
			"--- TODO.md\n+++ TODO.md (after sync)\n@@ -1 +1,3 @@\n a\n+b\n+c\n"},
		{"new file", "", "a\nb\n",
			"--- TODO.md\n+++ TODO.md (after sync)\n@@ -0,0 +1,2 @@\n+a\n+b\n"},
		{"context is three lines and distant changes are two hunks",
			"1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15\n",
			"A\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\nB\n",
			"--- TODO.md\n+++ TODO.md (after sync)\n@@ -1,4 +1,4 @@\n-1\n+A\n 2\n 3\n 4\n@@ -12,4 +12,4 @@\n 12\n 13\n 14\n-15\n+B\n"},
		{"no newline at end", "a\nb", "a\nc",
			"--- TODO.md\n+++ TODO.md (after sync)\n@@ -1,2 +1,2 @@\n a\n-b\n\\ No newline at end of file\n+c\n\\ No newline at end of file\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := UnifiedDiff("TODO.md", "TODO.md (after sync)", []byte(tt.a), []byte(tt.b)); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}
