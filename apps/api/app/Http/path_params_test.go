package http

import "testing"

func TestDecodePathSegment(t *testing.T) {
	for _, test := range []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "ASCII unchanged", input: "alice", want: "alice"},
		{name: "Chinese", input: "%E5%BC%A0%E4%B8%89", want: "张三"},
		{name: "raw Chinese", input: "张三", want: "张三"},
		{name: "literal plus", input: "a+b", want: "a+b"},
		{name: "encoded plus", input: "a%2Bb", want: "a+b"},
		{name: "bad escape", input: "%ZZ", wantErr: true},
		{name: "encoded slash", input: "a%2Fb", wantErr: true},
		{name: "encoded backslash", input: "a%5Cb", wantErr: true},
		{name: "encoded question", input: "a%3Fb", wantErr: true},
		{name: "encoded hash", input: "a%23b", wantErr: true},
		{name: "encoded NUL", input: "a%00b", wantErr: true},
		{name: "double encoding stays literal", input: "%252F", want: "%2F"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := DecodePathSegment(test.input)
			if test.wantErr {
				if err == nil {
					t.Fatalf("DecodePathSegment(%q) = %q, want error", test.input, got)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("DecodePathSegment(%q) = %q, %v; want %q", test.input, got, err, test.want)
			}
		})
	}
}
