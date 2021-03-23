package services

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/sirupsen/logrus"
)

// prettyFormatter - logrus formatter, support setting log time format and enable level color
type prettyFormatter struct {
	// TimestampFormat -default: 2006-01-02 15:04:05
	TimestampFormat string
	EnableColor     bool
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
	if len(entry.Data) != 0 {
		fields := make([]string, 0, len(entry.Data))
		for field := range entry.Data {
			fields = append(fields, field)
		}

		sort.Strings(fields)

		if f.EnableColor {
			_, _ = fmt.Fprintf(b, "\x1b[%dm", colorBlue)
		}
		for _, field := range fields {
			_, _ = fmt.Fprintf(b, "[%s:%v]", field, entry.Data[field])
		}
		if f.EnableColor {
			b.WriteString("\x1b[0m")
		}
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
