package util

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"
	"time"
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

func TestDuration(t *testing.T) {
	err := ErrInvalidDuration
	cases := []struct {
		retryInterval string
		err           error
		interval      time.Duration
	}{
		{"1d", nil, time.Hour * 24},
		{"0d", err, 0},

		{"1h", nil, time.Hour},
		{"23h", nil, time.Hour * 23},
		{"0h", err, 0},

		{"1m", nil, time.Minute},
		{"59m", nil, time.Minute * 59},
		{"0m", err, 0},

		{"1s", nil, time.Second},
		{"59s", nil, time.Second * 59},
		{"0s", err, 0},

		{"1ms", nil, time.Millisecond},
		{"999ms", nil, time.Millisecond * 999},
		{"0ms", err, 0},

		{"  1s", nil, time.Second},
		{"1s  ", nil, time.Second},
		{"    1s   ", nil, time.Second},
		{"1 s", err, 0},
		{"1h30m", err, 0},
		{"abcdef", err, 0},
		{"", err, 0},
		{"14294967296s", fmt.Errorf("%s", `strconv.ParseInt: parsing "14294967296": value out of range`), 0},
	}

	for _, c := range cases {
		d := NewDuration(c.retryInterval)
		err1 := d.ValidateAndParse()
		if !ErrMessageContains(err1, c.err) {
			t.Errorf("case %s failed: expected err %v, got %v", c.retryInterval, c.err, err1)
		}

		interval := d.GetDurationTime()
		if interval != c.interval {
			t.Errorf("case %s failed: expected interval %v, got %v", c.retryInterval, c.interval, interval)
		}
	}

	//random test
	rand.NewSource(time.Now().UnixNano())
	for i := 0; i < 10; i++ {
		str, duration := generateDuration()
		d := NewDuration(str)
		if d.ValidateAndParse() != nil {
			t.Errorf("random case failed: %s", str)
		}
		target := d.GetDurationTime()
		if duration != target {
			t.Errorf("random case failed: %s, %v, %v", str, duration, target)
		}
	}
}

func TestRandomString(t *testing.T) {
	length := 10
	s := RandomString(length)
	if length != len(s) {
		t.Errorf("random string length error,actual:%d, expected:%d", len(s), length)
	}
}

func generateDuration() (string, time.Duration) {
	unitstr := []string{
		"d", "h", "m", "s", "ms",
	}
	index := rand.Intn(len(IntervalUnits))
	num := rand.Intn(1000) + 1
	str := fmt.Sprintf("%d%s", num, unitstr[index])
	t := IntervalUnits[index] * time.Duration(num)
	return str, t
}
