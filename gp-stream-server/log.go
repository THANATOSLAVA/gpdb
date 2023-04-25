package gpss

import (
	"fmt"
	"github.com/sirupsen/logrus"
	"strings"
)

// Log levels, upper case is also ok
const (
	LogLevelPanic   = "panic"
	LogLevelFatal   = "fatal"
	LogLevelError   = "error"
	LogLevelWarn    = "warn"    // same as warning
	LogLevelWarning = "warning" // same as warn
	LogLevelInfo    = "info"
	LogLevelDebug   = "debug"
)

var (
	ErrInvalidLogLevel = fmt.Errorf("valid log level should be one of %s", logLevelSlice)
)

// Logger is gpss logger interface
type Logger interface {
	logrus.FieldLogger
	// CloseLogger will close the logger and release the resources, such as file descriptor or rotate goroutine
	CloseLogger()
}

// Glogger is a global logger for gpss program
// must be initialized by InitGlobalLogger() before use
var Glogger Logger

// InitGlobalLogger inits Glogger
func InitGlobalLogger(logger Logger) {
	Glogger = logger
}

// CheckLogLevel checks if the inputLevel is valid.
// If valid, it returns true and the the valid level after case handling
func CheckLogLevel(inputLevel string) (got string, ok bool) {
	got, ok = logLevelMap[strings.ToLower(inputLevel)]
	return got, ok
}

// internal use
var logLevelSlice = []string{
	LogLevelPanic,
	LogLevelFatal,
	LogLevelError,
	LogLevelWarn,
	LogLevelWarning,
	LogLevelInfo,
	LogLevelDebug,
}

var logLevelMap map[string]string

func init() {
	logLevelMap = make(map[string]string, len(logLevelSlice))
	for _, v := range logLevelSlice {
		logLevelMap[v] = v
	}
}
