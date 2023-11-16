package shared_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/stretchr/testify/assert"
	"gopkg.in/yaml.v2"
)

func TestConfigScheduleValidate(t *testing.T) {
	err := shared.ErrInvalidRetryInterval
	cases := []struct {
		retryInterval string
		err           error
		interval      time.Duration
	}{
		{"1d", nil, time.Hour * 24},
		{"25h", nil, time.Hour * 25},
		{"100m", nil, time.Minute * 100},
		{"61s", nil, time.Second * 61},
		{"0s", err, 0},
		{"999ms", nil, time.Millisecond * 999},
		{"1h30m", err, 0},
		{"abcdef", err, 0},
		{"", err, 0},
	}

	for _, c := range cases {
		cfg := shared.ConfigSchedule{
			RetryInterval: c.retryInterval,
			MaxRetries:    1,
		}
		err1 := cfg.Validate()
		if !util.ErrMessageContains(err1, c.err) {
			t.Errorf("case %s failed: expected err %v, got %v", c.retryInterval, c.err, err1)
		}

		interval := cfg.GetRetryInterval()
		if interval != c.interval {
			t.Errorf("case %s failed: expected interval %v, got %v", c.retryInterval, c.interval, interval)
		}
	}
}

func TestCronScheduleValue(t *testing.T) {
	cases := []struct {
		RunningDuration         string
		AutoStopRestartInterval string
		MaxRestartTimes         int
		QuitAtEOFAfter          string
	}{
		{"10s", "10s", 5, "12:00:00"},
	}
	for _, c := range cases {
		cfg := shared.ConfigSchedule{
			RunningDuration:         c.RunningDuration,
			AutoStopRestartInterval: c.AutoStopRestartInterval,
			MaxRestartTimes:         c.MaxRestartTimes,
			QuitAtEOFAfter:          c.QuitAtEOFAfter,
		}
		err1 := cfg.Validate()
		if err1 != nil {
			t.Errorf("case %s failed: can't validate ConfigSchedule, got %v", c.RunningDuration, err1)
		}
		runningDuration := cfg.GetRunningDuration()
		if runningDuration != (time.Second * 10) {
			t.Errorf("test running duration failed: expected %v, got %v", time.Second*10, runningDuration)
		}
		autoStopRestartInterval := cfg.GetAutoStopRestartInterval()
		if autoStopRestartInterval != (time.Second * 10) {
			t.Errorf("test restartduration failed: expected %v, got %v", time.Second*10, autoStopRestartInterval)
		}
		maxRestartTimes := cfg.GetMaxRestartTimes()
		if maxRestartTimes != 5 {
			t.Errorf("test maxRestartTimes failed: expected %d, got %d", 5, maxRestartTimes)
		}
		quitAtEOFAfter := cfg.GetQuitAtEOFAfter()
		if quitAtEOFAfter != "12:00:00" {
			t.Errorf("test quitAtEOFAfter failed: expected %s, got %s", "12:00:00", quitAtEOFAfter)
		}
	}
}

func TestCronScheduleValidate(t *testing.T) {
	cases := []struct {
		RunningDuration         string
		AutoStopRestartInterval string
		MaxRestartTimes         int
		QuitAtEOFAfter          string
		want                    error
	}{
		{"10s", "10s", 5, "12:00:00", nil},

		{"", "10s", 5, "12:00:00", nil},
		{"-1s", "10s", 5, "12:00:00", nil},
		{"-10", "10s", 5, "12:00:00", shared.ErrInvalidRunningDuration},
		{"-10s", "10s", 5, "12:00:00", shared.ErrInvalidRunningDuration},

		{"10s", "", 5, "12:00:00", nil},
		{"10s", "-1s", 5, "12:00:00", nil},
		{"10s", "-10", 5, "12:00:00", shared.ErrInvalidAutoStopRestartInterval},
		{"10s", "-10s", 5, "12:00:00", shared.ErrInvalidAutoStopRestartInterval},

		{"10s", "10s", 5, "25:61:61", shared.ErrInvalidQuitAtEOFAfter},
	}
	for _, c := range cases {
		cfg := shared.ConfigSchedule{
			RunningDuration:         c.RunningDuration,
			AutoStopRestartInterval: c.AutoStopRestartInterval,
			MaxRestartTimes:         c.MaxRestartTimes,
			QuitAtEOFAfter:          c.QuitAtEOFAfter,
		}
		err1 := cfg.Validate()
		if !util.ErrMessageContains(err1, c.want) {
			t.Errorf("case %s failed: expected err %v, got %v", c.RunningDuration, c.want, err1)
		}
	}
}

func TestNewConfigMetadata(t *testing.T) {
	cases := []struct {
		sche     string
		expected string
	}{
		{"", shared.DefaultSchemaName},
		{"xmen", "xmen"},
	}
	for _, c := range cases {
		m := shared.NewConfigMetadata(c.sche)
		assert.Equal(t, c.expected, m.Schema)
	}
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
		output := shared.ConfigGreenplumOutput{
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
	af, err := shared.NewAvroSourceDataFormat(&shared.AvroSourceDataFormatOpts{
		SourceColumnName: "c1",
		BytesToBase64:    true})
	Expect(err).To(Succeed())
	Expect(af).ToNot(BeNil())
	Expect(af.SourceColumnName).To(Equal("c1"))
	Expect(af.SchemaURL).To(Equal(""))
	Expect(af.SchemaPathOnGpdb).To(Equal(""))
	Expect(af.BytesToBase64).To(BeTrue())
	Expect(af.IgnoreDeserializeError).To(BeFalse())

	af, err = shared.NewAvroSourceDataFormat(&shared.AvroSourceDataFormatOpts{
		SourceColumnName: "c1",
		SchemaURL:        "http://url",
		BytesToBase64:    true})
	Expect(err).To(Succeed())
	Expect(af).ToNot(BeNil())
	Expect(af.SchemaURL).To(Equal("http://url"))
	Expect(af.SchemaPathOnGpdb).To(BeEmpty())

	af, err = shared.NewAvroSourceDataFormat(&shared.AvroSourceDataFormatOpts{
		SourceColumnName: "c1",
		SchemaPathOnGpdb: "/path/to/json",
		BytesToBase64:    true})
	Expect(err).To(Succeed())
	Expect(af).ToNot(BeNil())
	Expect(af.SchemaURL).To(BeEmpty())
	Expect(af.SchemaPathOnGpdb).To(Equal("/path/to/json"))

	af, err = shared.NewAvroSourceDataFormat(&shared.AvroSourceDataFormatOpts{
		SourceColumnName: "c1",
		SchemaURL:        "http://url",
		SchemaPathOnGpdb: "/path/to/json",
		BytesToBase64:    true})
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

func TestNewSourceCSVFormat(t *testing.T) {
	RegisterTestingT(t)
	_, err := shared.NewCSVSourceDataFormat(nil, &shared.CSVSourceDataFormatOpts{
		NewLine: "XX",
	})
	Expect(err).To(HaveOccurred())
	Expect(err.Error()).To(Equal("newline valid options: [CR, LF, CRLF]"))

	cases := []string{"CR", "LF", "CRLF"}
	for _, c := range cases {
		_, err = shared.NewCSVSourceDataFormat(nil, &shared.CSVSourceDataFormatOpts{
			NewLine: c,
		})
		Expect(err).NotTo(HaveOccurred())
	}
}

func TestNewSourceJSONLFormat(t *testing.T) {
	RegisterTestingT(t)
	jf, err := shared.NewJSONSourceDataFormat("name", "", true, "\n")
	Expect(err).To(BeNil())
	Expect(jf).NotTo(BeNil())
	Expect(jf.IsJsonl).To(BeTrue())
	Expect(jf.NewLine).To(Equal("\n"))
	Expect(jf.GetColumns()).To(Equal([]shared.Column{{Name: "name", Type: "JSON"}}))
}

func TestNewDelimitedSourceDataFormat(t *testing.T) {
	RegisterTestingT(t)
	columns := []shared.Column{{Name: "a"}, {Name: "b"}}
	f, err := shared.NewDelimitedSourceDataFormat(columns, "|", "eol", "'", `\`)
	Expect(err).To(BeNil())
	Expect(f).NotTo(BeNil())
	Expect(f.GetColumns()).To(Equal(columns))
	Expect(f.Delimiter).To(Equal("|"))
	Expect(f.Quote).To(Equal("'"))
	Expect(f.Escape).To(Equal("\\"))
	Expect(f.EolPrefix).To(Equal("eol"))
}

func TestNewSourceProtobufFormat(t *testing.T) {
	RegisterTestingT(t)
	columns := []shared.Column{{Name: "a"}, {Name: "b"}}
	f, err := shared.NewProtobufSourceDataFormat(columns)
	Expect(err).To(BeNil())
	Expect(f).NotTo(BeNil())
	Expect(f.GetColumns()).To(Equal(columns))
}

func TestNewTargetCSVFormat(t *testing.T) {
	RegisterTestingT(t)
	_, err := shared.NewCSVTargetDataFormat(nil, &shared.CSVTargetDataFormatOpts{
		NewLine: "XX",
	})
	Expect(err).To(HaveOccurred())
	Expect(err.Error()).To(Equal("newline valid options: [CR, LF, CRLF]"))

	cases := []string{"CR", "LF", "CRLF"}
	for _, c := range cases {
		_, err = shared.NewCSVTargetDataFormat(nil, &shared.CSVTargetDataFormatOpts{
			NewLine: c,
		})
		Expect(err).NotTo(HaveOccurred())
	}
}

func TestNewTargetJSONLFormat(t *testing.T) {
	RegisterTestingT(t)
	columns := []shared.Column{{Name: "a"}, {Name: "b"}}
	jf, err := shared.NewJSONTargetDataFormat(columns, true, "\n")
	Expect(err).To(BeNil())
	Expect(jf).NotTo(BeNil())
	Expect(jf.IsJsonLines).To(BeTrue())
	Expect(jf.NewLine).To(Equal("\n"))
}

func TestIgnoredColumnCount(t *testing.T) {
	RegisterTestingT(t)
	cases := []struct {
		columns []shared.Column
		count   int
	}{
		{columns: []shared.Column{}, count: 0},
		{columns: []shared.Column{{Name: "a"}}, count: 0},
		{columns: []shared.Column{{Name: "a", Type: shared.KeywordIgnored}, {Name: "b"}}, count: 1},
	}
	for _, c := range cases {
		Expect(shared.IgnoredColumnCount(c.columns)).To(Equal(c.count))
	}
}

func TestFormatColumnsToString(t *testing.T) {
	RegisterTestingT(t)
	cases := []struct {
		columns []shared.Column
		result  string
	}{
		{columns: []shared.Column{}, result: ""},
		{columns: []shared.Column{{Name: "a", Type: shared.KeywordIgnored}, {Name: "a", Type: shared.KeywordIgnored}}, result: ""},
		{columns: []shared.Column{{Name: "a", Type: "int"}, {Name: "b", Type: "text"}}, result: "a int, b text"},
		{columns: []shared.Column{{Name: "a", Type: "Int"}, {Name: "b", Type: "TEXT"}}, result: "a int, b text"},
		{columns: []shared.Column{{Name: "a", Type: "Int"}, {Name: "b", Type: shared.KeywordIgnored}}, result: "a int, b __ignored__"},
	}
	for _, c := range cases {
		Expect(shared.FormatColumnsToString(c.columns)).To(Equal(c.result))
	}
}

func TestColumnMappingsUnmarshal(t *testing.T) {
	RegisterTestingT(t)
	var (
		style1 = `
- NAME: id
  EXPRESSION: c1`
		style2 = `
id: c1`
		style3 = `
- id: c1`
	)

	cases := []struct {
		yml    string
		result []shared.ColumnMap
	}{
		{yml: style1, result: []shared.ColumnMap{{Name: "id", Expression: "c1"}}},
		{yml: style2, result: []shared.ColumnMap{{Name: "id", Expression: "c1"}}},
		{yml: style3, result: []shared.ColumnMap{{Name: "id", Expression: "c1"}}},
	}
	for _, c := range cases {
		result := make(shared.ColumnMappings, 0)
		err := yaml.UnmarshalStrict([]byte(c.yml), &result)
		Expect(err).NotTo(HaveOccurred())
		Expect(len(result)).To(Equal(len(c.result)))
		for i := 0; i < len(result); i++ {
			Expect(result[i]).To(Equal(c.result[i]))
		}
	}
}

func TestPasswordFunctions(t *testing.T) {
	RegisterTestingT(t)
	cases := []struct {
		password string
		shadowed bool
		expected string
	}{
		{password: "abc", shadowed: false, expected: "abc"},
		{password: "SHADOW:abc", shadowed: true, expected: "abc"},
	}
	for _, c := range cases {
		Expect(shared.IsPasswordShadowed(c.password)).To(Equal(c.shadowed))
		Expect(shared.GetPassword(c.password)).To(Equal(c.expected))

		connection := &shared.GreenplumConnection{Password: c.password}
		Expect(connection.IsPasswordShadowed()).To(Equal(c.shadowed))
		Expect(connection.GetPassword()).To(Equal(c.expected))
	}
}
