package services

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/sirupsen/logrus"
)

const noneLogField = "-"

var KnownLogFieldNames = []string{LogFieldJobId}

// prettyFormatter - logrus formatter, support setting log time format and enable level color
type prettyFormatter struct {
	// TimestampFormat -default: 2006-01-02 15:04:05
	TimestampFormat string
	EnableColor     bool
	IncludeFields   bool
}

// Format an log entry
func (f *prettyFormatter) Format(entry *logrus.Entry) ([]byte, error) {
	levelColor := getColorByLevel(entry.Level)

	timestampFormat := f.TimestampFormat
	if timestampFormat == "" {
		timestampFormat = gpss.DateTimeFormat
	}

	b := &bytes.Buffer{}

	// output log datetime
	b.WriteString(entry.Time.Format(timestampFormat) + " ")

	// output log fields
	f.writeFields(b, entry)

	// output pid
	b.WriteString(pid)
	b.WriteString(" ")

	// output log level
	level := strings.ToUpper(entry.Level.String())
	if f.EnableColor {
		_, _ = fmt.Fprintf(b, "\x1b[%dm[%s]\x1b[0m:", levelColor, level)
	} else {
		_, _ = fmt.Fprintf(b, "[%s]", level)
	}

	// output log message
	b.WriteString(" " + entry.Message)

	// output newline
	b.WriteByte('\n')

	return b.Bytes(), nil
}

func (f *prettyFormatter) writeFields(b *bytes.Buffer, entry *logrus.Entry) {
	if f.EnableColor {
		_, _ = fmt.Fprintf(b, "\x1b[%dm", colorBlue)
	}
	if f.IncludeFields {
		for _, field := range KnownLogFieldNames {
			if v, ok := entry.Data[field]; ok {
				b.WriteString(v.(string))
			} else {
				b.WriteString(noneLogField)
			}
			b.WriteString(" ")
		}
	}
	if f.EnableColor {
		b.WriteString("\x1b[0m")
	}
}

const (
	colorRed    = 31
	colorGreen  = 32
	colorYellow = 33
	colorBlue   = 36
)

func getColorByLevel(level logrus.Level) int {
	switch level {
	case logrus.InfoLevel:
		return colorBlue
	case logrus.DebugLevel, logrus.TraceLevel:
		return colorGreen
	case logrus.WarnLevel:
		return colorYellow
	case logrus.ErrorLevel, logrus.FatalLevel, logrus.PanicLevel:
		return colorRed
	default:
		return colorBlue
	}
}

// csvFormatter for customer
type csvFormatter struct {
	csvw          *csv.Writer
	buf           *bytes.Buffer
	w             io.Writer
	split         bool // split entry message by ","
	withLevel     bool
	includeFields bool
}

func newCSVFormatter(split bool, withLevel, includeFields bool) *csvFormatter {
	csvw, buf := newBufAndCSVWriter()
	return &csvFormatter{
		csvw:          csvw,
		buf:           buf,
		split:         split,
		withLevel:     withLevel,
		includeFields: includeFields,
	}
}

func newBufAndCSVWriter() (*csv.Writer, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	csvw := csv.NewWriter(buf)
	return csvw, buf
}

// Format data as CSV
func (c *csvFormatter) Format(entry *logrus.Entry) ([]byte, error) {
	var buf *bytes.Buffer
	if nil != entry.Buffer {
		buf = entry.Buffer
	} else {
		buf = &bytes.Buffer{}
	}
	c.setOutput(buf)
	timestamp := entry.Time.Format(gpss.DateTimeStampFormat)

	var line = []string{timestamp}

	if c.includeFields {
		for _, field := range KnownLogFieldNames {
			if v, ok := entry.Data[field]; ok {
				line = append(line, v.(string))
			} else {
				line = append(line, noneLogField)
			}
		}
	}

	line = append(line, pid)
	if c.withLevel {
		line = append(line, entry.Level.String())
	}
	if c.split {
		line = append(line, strings.Split(entry.Message, comma)...)
	} else {
		line = append(line, entry.Message)
	}
	err := c.writeAll([][]string{line})
	return buf.Bytes(), err
}

func (c *csvFormatter) setOutput(w io.Writer) {
	c.w = w
}

func (c *csvFormatter) writeAll(data [][]string) (err error) {
	err = c.csvw.WriteAll(data)
	if nil != err {
		return
	}
	_, err = io.Copy(c.w, c.buf)
	if c.buf.Cap() > maxBufferSize {
		c.reset()
	}
	return
}

func (c *csvFormatter) reset() {
	if c.buf.Cap() > maxBufferSize {
		c.csvw, c.buf = newBufAndCSVWriter()
	}
}
