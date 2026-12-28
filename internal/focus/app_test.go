package focus

import "testing"

func TestAppLink(t *testing.T) {
	tests := []struct{ id, want string }{
		{"local_5b9b88e1-c5c7-4e3a-b80b-b7c48e869f6c", "claude://code/continue?session=local_5b9b88e1-c5c7-4e3a-b80b-b7c48e869f6c"},
		{"", ""},
		{"5b9b88e1-c5c7-4e3a-b80b-b7c48e869f6c", ""},
		{"local_1&source=x", ""},
	}
	for _, tt := range tests {
		if got := appLink(tt.id); got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.id, got, tt.want)
		}
	}
}
