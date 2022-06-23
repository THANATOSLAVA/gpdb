package fileload

import (
	"context"
	"errors"
	"fmt"
	"io/ioutil"
	"os"
	"testing"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/stretchr/testify/assert"
)

func TestIoworkerChunk(t *testing.T) {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpkafkaE2e, Dir: "./"})
	gpss.InitGlobalLogger(l)
	filename := "/tmp/gen.csv"
	err := ioutil.WriteFile(filename, []byte("test"), 0644)
	assert.NoError(t, err)
	flow := flow.NewChannel()
	flow.Open()
	mfc, err := format.NewSingleFormatContainer(&shared.CSVFormat{}, 0)
	assert.NoError(t, err)

	fr := NewFileReader("id", []string{filename}, mfc, flow, false, "", false)
	ctx := context.Background()
	go func() { // need to get data from the channel, otherwise the ioworker will hang
		content := flow.Get(ctx)
		str := string(content.GetData()[0].Bytes())
		// formater will add a newline if there is no newline
		assert.Equal(t, str, "test\n")
	}()
	rd, err := os.Open(filename)
	assert.NoError(t, err)
	re := fr.ioworkerChunk(ctx, rd, filename)
	time.Sleep(time.Second) // wait for the goroutine to finish
	assert.Equal(t, re, nil)
}

func TestGetCsvOptions(t *testing.T) {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpkafkaE2e, Dir: "./"})
	gpss.InitGlobalLogger(l)
	cases := []struct {
		quote      string
		esc        string
		newline    string
		quoteAns   byte
		escAns     byte
		newlineAns byte
		iscrlf     bool
		header     bool
		headerAns  bool
		err        error
	}{
		{";", "|", "CR", ';', '|', '\r', false, true, true, nil},
		{"\x12", "\x1e", "CRLF", '\x12', '\x1e', '\n', true, false, false, nil},
		{";;", "\\", "LF", '"', '\\', '\n', false, false, false,
			fmt.Errorf("quote must be single ASCII character, ';;' is not suppoted for csv file")},
	}
	for _, c := range cases {
		mfc, err := format.NewSingleFormatContainer(&shared.CSVFormat{Quote: c.quote, Escape: c.esc, NewLine: c.newline, Header: c.header}, 0)
		assert.NoError(t, err)
		flow := flow.NewChannel()
		fr := NewFileReader("id", []string{"/tmp/gen.csv"}, mfc, flow, false, "", false)
		quote, escape, newline, iscrlf, header, err := fr.getCsvOptions()
		assert.Equal(t, quote, c.quoteAns)
		assert.Equal(t, escape, c.escAns)
		assert.Equal(t, newline, c.newlineAns)
		assert.Equal(t, iscrlf, c.iscrlf)
		assert.Equal(t, header, c.headerAns)
		assert.Equal(t, err, c.err)
	}
}

func TestGetDeliOptions(t *testing.T) {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpkafkaE2e, Dir: "./"})
	gpss.InitGlobalLogger(l)
	cases := []struct {
		quote    string
		esc      string
		eol      string
		quoteAns byte
		escAns   byte
		eolAns   []byte
		fmtTyp   formatType
		err      error
	}{
		{";", "|", "CR&&LF", ';', '|', []byte("CR&&LF\n"), QuoteEsc, nil},
		{"\x12", "\x1e", "CR**LF", '\x12', '\x1e', []byte("CR**LF\n"), QuoteEsc, nil},
		{"", "\x12", "CR**LF", 0, '\x12', []byte("CR**LF\n"), NoQuoteEsc, nil},
		{"", "", "CR**LF", 0, 0, []byte("CR**LF\n"), NoQuoteNoEsc, nil},
		{";", "", "CR**LF", ';', 0, []byte("CR**LF\n"), NoQuoteNoEsc,
			errors.New("delimited format with quote and without escape is not supported, please specify a escape character")},
		{";", "\\", "12345678901234567890", 0, 0, []byte(nil), NoQuoteNoEsc,
			fmt.Errorf("eol:12345678901234567890 is longer than 16 bytes, not supported now")},
	}
	for _, c := range cases {
		mfc, err := format.NewSingleFormatContainer(&shared.DelimitedFormat{Quote: c.quote, Escape: c.esc, EolPrefix: c.eol}, 0)
		assert.NoError(t, err)
		flow := flow.NewChannel()
		fr := NewFileReader("id", []string{"/tmp/gen.csv"}, mfc, flow, false, "", false)
		quote, escape, eol, fmtAns, err := fr.getDeliOptions()
		assert.Equal(t, quote, c.quoteAns)
		assert.Equal(t, escape, c.escAns)
		assert.Equal(t, eol, c.eolAns)
		assert.Equal(t, fmtAns, c.fmtTyp)
		assert.Equal(t, err, c.err)
	}
}

func TestGetDataBlockCSV(t *testing.T) {
	datastr1 := `line1,2,'
3',4
line2,2,3,4
line3,'\'2',3,4
line4,not,included in,block`
	datastr2 := "line1;2;3\r\nline2;col2;:col3\r\n:\r\nline3:\r\n|:\r\n:"
	cases := []struct {
		datastr  string
		quote    byte
		escape   byte
		newline  byte
		isCRLF   bool
		header   bool
		blockEnd int
	}{
		{datastr1, '\'', '\\', '\n', false, false, 43},
		{datastr1, 0x27, 0x5C, 0x0A, false, false, 43},
		{datastr1, 0x27, 0x5C, 0x0A, false, true, 15},
		{datastr2, ':', '|', 0, true, false, 32},
	}
	for _, c := range cases {
		dataEnd := getDataBlockCSV([]byte(c.datastr), 40, c.quote, c.escape, c.newline, c.isCRLF, c.header)
		assert.Equal(t, dataEnd, c.blockEnd)
	}
}

func TestGetDataBlockDeli(t *testing.T) {
	cases := []struct {
		data    []byte
		end     int
		eol     []byte
		fmtType formatType
	}{
		{[]byte(`lin1||col2||col\||3||col4$$
lin2||col2||col3||col4$$
lin3||col2||col\&&3||col4\\\$$
`), 53, []byte(`$$
`), NoQuoteEsc},

		{[]byte(`"line1"||"col2"||"col3"$$
"lin2\"$$"||"col\||2"||"col\"$$
\$$3`), 26, []byte(`"$$
`), QuoteEsc},

		{[]byte(`"line1"||"col2"||"col3\"$*
still lin1\"$*col\||22||\"col\"$*
\$*"`), -1, []byte(`"$*
	`), QuoteEsc},

		{[]byte(`"line1"||"col2"||"col3"$$
"lin2\"$$"||"col\||2"||"col\"$$
\$$3`), 58, []byte(`$$
`), NoQuoteNoEsc},
	}

	for _, c := range cases {
		dataEnd := getDataBlockDeli(c.data, 20, c.eol, '\\', c.fmtType)
		assert.Equal(t, dataEnd, c.end)
	}
}
