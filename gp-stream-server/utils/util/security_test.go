package util

import "testing"

func TestMaskSensitiveFields(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{``, ``},
		// not match
		{` u:abc, `, ` u:abc, `},
		{` pssword:abc, `, ` pssword:abc, `},

		// not quoted, match
		{`password: abc`, `password: ******`},
		{`password: abc"d`, `password: ******`},
		{`sasl.password: abc'"d`, `sasl.password: ******`},
		{`PASSWORD: abc`, `PASSWORD: ******`},
		{`PASSWORD: !@#$%^&*()?><:{}[]';abc`, `PASSWORD: ******`},
		{`user: xmen password: abc`, `user: xmen password: ******`},
		{`user: xmen password: abc\n sth`, `user: xmen password: ******`},
		{`password  : abc`, `password: ******`},
		{`password:     abc`, `password: ******`},
		{`password:abc'"d!@#$
		  balabala\n sasl.password:bcd`,
			`password: ******
		  balabala\n sasl.password: ******`},

		// quoted, match
		{`user: xmen password: "abc"`, `user: xmen password: ******`},
		{`password:"abc"
		  balabala\n sasl.password: bcd`,
			`password: ******
		  balabala\n sasl.password: ******`},
	}
	for _, c := range cases {
		got := MaskSensitiveFields(c.input)
		if got != c.want {
			t.Errorf("filter(%v) got %v != want %v", c.input, got, c.want)
		}
	}
}
