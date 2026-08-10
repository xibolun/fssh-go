package version

import "testing"

func TestFormat(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "development", value: "dev", want: "fssh dev"},
		{name: "release", value: "v0.1.0", want: "fssh v0.1.0"},
		{name: "empty falls back to development", value: "", want: "fssh dev"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Format(tt.value); got != tt.want {
				t.Fatalf("Format(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}
