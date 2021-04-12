package shared_test

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

func TestConfigScheduleValidate(t *testing.T) {
	err := shared.ErrInvalidRetryInterval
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
		cfg := shared.ConfigSchedule{
			RetryInterval: c.retryInterval,
			MaxRetries:    1,
		}
		err1 := cfg.Validate()
		if err1 != nil && c.err != nil {
			if err1.Error() != c.err.Error() {
				t.Errorf("case %s failed: expected err %v, got %v", c.retryInterval, c.err, err1)
			}
		} else {
			if err1 != c.err {
				t.Errorf("case %s failed: expected err %v, got %v", c.retryInterval, c.err, err1)
			}
		}

		interval := cfg.GetRetryInterval()
		if interval != c.interval {
			t.Errorf("case %s failed: expected interval %v, got %v", c.retryInterval, c.interval, interval)
		}
	}

	//random test
	rand.Seed(time.Now().UnixNano())
	for i := 0; i < 10; i++ {
		str, interval := generateDuration()
		cfg := shared.ConfigSchedule{
			RetryInterval: str,
			MaxRetries:    1,
		}
		if cfg.Validate() != nil {
			t.Errorf("random case failed: %s", str)
		}
		target := cfg.GetRetryInterval()
		if interval != target {
			t.Errorf("random case failed: %s, %v, %v", str, interval, target)
		}
	}
}

func generateDuration() (string, time.Duration) {
	units := shared.IntervalUnits
	unitstr := []string{
		"d", "h", "m", "s", "ms",
	}
	index := rand.Intn(len(units))
	num := rand.Intn(1000) + 1
	str := fmt.Sprintf("%d%s", num, unitstr[index])
	t := units[index] * time.Duration(num)
	return str, t
}

func TestErrorLimit(t *testing.T) {
	cases := []struct {
		str     string
		count   int64
		percent int
		err1    error
		err2    error
	}{
		{"0", 0, 0, nil, nil},
		{"", 0, 0, nil, nil},
		{"1", 0, 0, shared.ErrLimitInvalid, nil},
		{"2", 2, 0, nil, nil},
		{"2%", 0, 2, nil, nil},
		{"100%", 0, 0, nil, shared.ErrLimitInvalid},
		{"abc", 0, 0, nil, shared.ErrLimitInvalid},
		{"abc%", 0, 0, nil, shared.ErrLimitInvalid},
	}

	for _, c := range cases {
		el, err := shared.NewErrorLimit(c.str)
		if err != c.err1 {
			t.Errorf("random case failed: %v", c)
		}
		count, percent, err := el.Get()
		if count != c.count || percent != c.percent || err != c.err2 {
			t.Errorf("random case failed: %v", c)
		}
	}
}

func TestOutputValidate(t *testing.T) {
	cases := []struct {
		mode         string
		matchColumns []string
		wantErr      error
	}{
		{shared.ModeInsert, nil, nil},
		{shared.ModeUpdate, nil, shared.ErrMissingMatchColumns},
		{shared.ModeMerge, nil, shared.ErrMissingMatchColumns},
		{shared.ModeUpdate, []string{"a", "b"}, nil},
		{shared.ModeMerge, []string{"a", "b"}, nil},
		{"invalid", nil, shared.ErrUnknownMode},
	}

	for i, c := range cases {
		output := shared.ConfigOutput{
			Mode:         c.mode,
			MatchColumns: c.matchColumns,
		}
		err := output.Validate()
		if !util.ErrMessageEqual(err, c.wantErr) {
			t.Errorf("got: %v != want: %v, in case[%v]: %v\n", err, c.wantErr, i, c)
		}
	}
}

func TestNewAvroFormat(t *testing.T) {
	RegisterTestingT(t)
	af, err := shared.NewAvroFormat("c1", "", "", true, false)
	Expect(err).To(Succeed())
	Expect(af).ToNot(BeNil())
	Expect(af.SourceColumnName).To(Equal("c1"))
	Expect(af.SchemaURL).To(Equal(""))
	Expect(af.SchemaPathOnGpdb).To(Equal(""))
	Expect(af.BytesToBase64).To(BeTrue())
	Expect(af.IgnoreDeserializeError).To(BeFalse())

	af, err = shared.NewAvroFormat("c1", "http://url", "", true, false)
	Expect(err).To(Succeed())
	Expect(af).ToNot(BeNil())
	Expect(af.SchemaURL).To(Equal("http://url"))
	Expect(af.SchemaPathOnGpdb).To(BeEmpty())

	af, err = shared.NewAvroFormat("c1", "", "/path/to/json", true, false)
	Expect(err).To(Succeed())
	Expect(af).ToNot(BeNil())
	Expect(af.SchemaURL).To(BeEmpty())
	Expect(af.SchemaPathOnGpdb).To(Equal("/path/to/json"))

	af, err = shared.NewAvroFormat("c1", "http://url", "/path/to/json", true, false)
	Expect(err).To(HaveOccurred())
	Expect(af).To(BeNil())
}

func compareStringArray(a, b []string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func TestParseCustomParamString(t *testing.T) {
	cases := []struct {
		input  string
		expect []string
		err    string
	}{
		{``, []string{}, ""},
		{`a="1"`, []string{`a="1"`}, ""},
		{`a='1'`, []string{`a='1'`}, ""},
		{`  a ="1"  `, []string{`a="1"`}, ""},                             // filter whitespace
		{`a中b文c="a中b文c"`, []string{`a中b文c="a中b文c"`}, ""},                  //unicode
		{`aaa="b""b"`, []string{`aaa="b""b"`}, ""},                        // escape double quote
		{`aaa='b''b'`, []string{`aaa='b''b'`}, ""},                        // escape single quote
		{`aaa="test",bbb="123"`, []string{`aaa="test"`, `bbb="123"`}, ""}, // multiple options
		{`a='1""2'`, []string{`a='1""2'`}, ""},                            // double quote in single quote
		{`a="1''2"`, []string{`a="1''2"`}, ""},                            // single quote in double quote
		{`aaa=""`, []string{`aaa=""`}, ""},                                // empty value

		{`="b"`, nil, "missing key"},
		{`aaa=`, nil, "missing value"},
		{`aaa"=b"`, nil, `unexpected "`},
		{`aaa,bbb="b"`, nil, "unexpected ,"},
		{`aaa="bbb",`, nil, "missing key"},
		{`aaa="bbb",aa`, nil, "missing equal sign before eof"},
	}

	for _, c := range cases {
		output, err := shared.ParseCustomParamString(c.input)
		if !compareStringArray(output, c.expect) {
			t.Fail()
		}
		if err == nil {
			if c.err != "" {
				t.Fail()
			}
		} else {
			if c.err == "" {
				fmt.Println(err, c.err)
				t.Fail()
			}
			if !strings.Contains(err.Error(), c.err) {
				fmt.Println(err, c.err)
				t.Fail()
			}
		}

	}
}
