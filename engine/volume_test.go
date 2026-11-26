package engine

import "testing"

func TestNormalizeDrive(t *testing.T) {
	valid := map[string]string{
		"C:":   "C:",
		"c:":   "C:",
		"D:\\": "D:",
		" E: ": "E:",
	}
	for input, want := range valid {
		got, err := normalizeDrive(input)
		if err != nil || got != want {
			t.Fatalf("normalizeDrive(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", "C", "C:\\folder", "\\\\.\\C:"} {
		if _, err := normalizeDrive(input); err == nil {
			t.Fatalf("normalizeDrive(%q) succeeded", input)
		}
	}
}
