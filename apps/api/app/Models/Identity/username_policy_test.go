package identity

import "testing"

func TestUsernamePolicyUnicode(t *testing.T) {
	tests := []struct {
		name     string
		username string
		policy   UsernamePolicy
		want     string
	}{
		{name: "single Han character", username: "张", policy: UsernamePolicy{MinLength: 2, MaxLength: 20, Charset: "unicode_letters_numbers"}, want: MessageUsernameTooShort},
		{name: "two Han characters", username: "张三", policy: UsernamePolicy{MinLength: 2, MaxLength: 20, Charset: "unicode_letters_numbers"}},
		{name: "Han and hyphen digits", username: "用户-123", policy: UsernamePolicy{MinLength: 2, MaxLength: 20, Charset: "unicode_letters_numbers"}},
		{name: "extension Han code points", username: "𠀀𠀁", policy: UsernamePolicy{MinLength: 2, MaxLength: 20, Charset: "unicode_letters_numbers"}},
		{name: "fullwidth letters", username: "ＡＢＣ", policy: UsernamePolicy{MinLength: 2, MaxLength: 20, Charset: "unicode_letters_numbers"}},
		{name: "emoji rejected", username: "user😀", policy: UsernamePolicy{MinLength: 2, MaxLength: 20, Charset: "unicode_letters_numbers"}, want: MessageUsernameCharset},
		{name: "ASCII mode still rejects Han", username: "张三", policy: UsernamePolicy{MinLength: 3, MaxLength: 20, Charset: "ascii"}, want: MessageUsernameTooShort},
		{name: "custom minimum still applies", username: "ab", policy: UsernamePolicy{MinLength: 3, MaxLength: 20, Charset: "ascii"}, want: MessageUsernameTooShort},
		{name: "trimmed required value", username: "  ", policy: UsernamePolicy{MinLength: 2, Charset: "unicode_letters_numbers"}, want: MessageUsernameRequired},
		{name: "trimmed surrounding whitespace", username: "  张三  ", policy: UsernamePolicy{MinLength: 2, Charset: "unicode_letters_numbers"}},
		{name: "reserved name case insensitive", username: "ADMIN", policy: UsernamePolicy{MinLength: 2, Charset: "unicode_letters_numbers", Reserved: []string{" admin "}}, want: MessageUsernameReserved},
		{name: "maximum counts characters not bytes", username: "中文用ab", policy: UsernamePolicy{MinLength: 2, MaxLength: 5, Charset: "unicode_letters_numbers"}},
		{name: "over maximum", username: "中文用abc", policy: UsernamePolicy{MinLength: 2, MaxLength: 5, Charset: "unicode_letters_numbers"}, want: MessageUsernameTooLong},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ok, reason := test.policy.Validate(test.username)
			if test.want == "" {
				if !ok || reason != "" {
					t.Fatalf("Validate(%q) = %v, %q; want accepted", test.username, ok, reason)
				}
				return
			}
			if ok || reason != test.want {
				t.Fatalf("Validate(%q) = %v, %q; want false, %q", test.username, ok, reason, test.want)
			}
		})
	}
}
