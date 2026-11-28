package proxmox

import "testing"

func TestNormalizeAPIURL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "adds api2 json path",
			in:   "https://example.com:8006",
			want: "https://example.com:8006/api2/json",
		},
		{
			name: "preserves existing api2 json path",
			in:   "https://example.com:8006/api2/json",
			want: "https://example.com:8006/api2/json",
		},
		{
			name: "trims trailing slash",
			in:   "https://example.com:8006/",
			want: "https://example.com:8006/api2/json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeAPIURL(tt.in); got != tt.want {
				t.Fatalf("normalizeAPIURL(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
