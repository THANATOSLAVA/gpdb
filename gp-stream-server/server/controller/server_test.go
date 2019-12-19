package controller

import (
	"testing"
)

func TestFilter(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		// not match
		{``, ``},
		{` u:abc, `, ` u:abc, `},
		{`password: "abc`, `password: "abc`},
		{`password: abc`, `password: abc`},
		{`password: abc"`, `password: abc"`},

		// match
		{`password:"abc"`, `password: "*"`},
		{`PASSWORD:"abc"`, `PASSWORD: "*"`},
		{`Password:"abc"`, `Password: "*"`},
		{`PassWORD:"abc"`, `PassWORD: "*"`},
		{`"password":"abc"`, `password: "*"`},
		{`password: "abc"`, `password: "*"`},
		{`password  : "abc"`, `password: "*"`},
		{`password:     "abc"`, `password: "*"`},
		{`"password":"abc" middle password:"bcd"`, `password: "*" middle password: "*"`},
		{`password:"abc" something else"`, `password: "*" something else"`},
		{`user: xmen "password":"abc"`, `user: xmen password: "*"`},
		{`user: xmen "password":"abc" sth`, `user: xmen password: "*" sth`},
		{`user: "xmen" password":"abc" sth`, `user: "xmen" password: "*" sth`},
		{`user: "xmen" "password:"abc" sth`, `user: "xmen" password: "*" sth`},
		{`"user:"testpass" Password:"test123" database:"testdb" > source:<topic"`, `"user:"testpass" Password: "*" database:"testdb" > source:<topic"`},
	}
	for _, c := range cases {
		got := filter(c.input)
		if got != c.want {
			t.Errorf("filter(%v) got %v != want %v", c.input, got, c.want)
		}
	}
}
