package repl

import (
	"reflect"
	"testing"
)

func TestSplitArgs(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{
			in:   `schedule "0 2 * * *" "/usr/local/bin/backup.sh --all"`,
			want: []string{"schedule", "0 2 * * *", "/usr/local/bin/backup.sh --all"},
		},
		{
			in:   `su web-01`,
			want: []string{"su", "web-01"},
		},
		{
			in:   `install nginx htop curl`,
			want: []string{"install", "nginx", "htop", "curl"},
		},
	}

	for _, tc := range tests {
		got := splitArgs(tc.in)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("splitArgs(%q) = %#v, want %#v", tc.in, got, tc.want)
		}
	}
}

