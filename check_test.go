package workerkit

import "testing"

func TestVersionIn(t *testing.T) {
	cases := []struct {
		file, text, want string
		ok               bool
	}{
		{"version.go", "const (\n\tVersion = \"1.0.0\"\n)\n", "1.0.0", true},
		{"version.go", "package x\n\nconst Version = \"0.2.3\"\n", "0.2.3", true},
		{"version.go", "// Version = \"9\"\nconst Other = \"x\"\n", "", false},
		{"version.ts", "export const version: string = \"0.0.5\",\n  releaseDate = \"x\"\n", "0.0.5", true},
		{"version.ts", "export const version = '1.2.3';\n", "1.2.3", true},
		{"version.ts", "export const releaseVersion = \"4\"\n", "", false},
	}
	for _, c := range cases {
		got, ok := VersionIn(c.file, c.text)
		if got != c.want || ok != c.ok {
			t.Errorf("VersionIn(%s, %q) = %q, %v", c.file, c.text, got, ok)
		}
	}
}

func TestFullVersion(t *testing.T) {
	for in, want := range map[string]string{"1.27": "1.27.0", "1.27.4": "1.27.4", "1.27rc1": "1.27rc1"} {
		if got := fullVersion(in); got != want {
			t.Errorf("fullVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
