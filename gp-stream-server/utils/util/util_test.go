package util

import (
	"reflect"
	"testing"
)

func TestIsWithinRangeInt64(t *testing.T) {
	cases := []struct {
		val   int64
		begin int64
		end   int64
		want  bool
		err   error
	}{
		{1, 5, 4, false, errWithinRange},
		{3, 4, 10, false, nil},
		{11, 4, 10, false, nil},
		{5, 1, 8, true, nil},
		{5, 5, 6, true, nil},
		{5, 5, 5, true, nil},
	}
	for i, c := range cases {
		got1, got2 := IsWithinRangeInt64(c.val, c.begin, c.end)
		if !reflect.DeepEqual(got1, c.want) || !reflect.DeepEqual(got2, c.err) {
			t.Errorf("got: %v, %v != %v, %v in case %v: %v\n", got1, got2, c.want, c.err, i, c)
		}
	}
}

func TestErrMessageCheck(t *testing.T) {
	cases := []struct {
		a    error
		b    error
		typ  int
		want bool
	}{
		{nil, nil, 2, true},                        // nil nil for unknown type
		{errWithinRange, errWithinRange, 2, false}, // both not nil for unknown type
		{nil, nil, errMessageCheckTypeEqual, true},
		{nil, nil, errMessageCheckTypeContains, true},
		{nil, errWithinRange, errMessageCheckTypeEqual, false},
		{errWithinRange, nil, errMessageCheckTypeEqual, false},
		{errWithinRange, nil, errMessageCheckTypeContains, false},
		{nil, errWithinRange, errMessageCheckTypeContains, false},
		{errWithinRange, errWithinRange, errMessageCheckTypeEqual, true},
		{errWithinRange, errWithinRange, errMessageCheckTypeContains, true},
		{ErrWrap(errWithinRange, "some message"), errWithinRange, errMessageCheckTypeContains, true},
		{errWithinRange, ErrWrap(errWithinRange, "some message"), errMessageCheckTypeContains, false},
	}
	for i, c := range cases {
		got := errMessageCheck(c.a, c.b, c.typ)
		if got != c.want {
			t.Errorf("case %v: got: %v != want: %v", i, got, c.want)
		}
	}

}
