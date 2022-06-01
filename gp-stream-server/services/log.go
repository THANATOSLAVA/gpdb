package services

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"os/signal"
	"os/user"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/sirupsen/logrus"
)

/*
log component

	* output
		* output to file default debug level
		* output to stdout default info level

	* rotate
		handle siguser2 signal to rotate server log file
		handle siguser1 signal to rotate progress log file

	* default log filename
		set by user, default is {ProgramName}_{date}.log
		ex: gpss_20200708.log

	* default location
		~/gpAdminLogs/gpss_20200708.log

*/

const (
	gpAdminLogs          = "/gpAdminLogs"
	defaultBackendLevel  = gpss.LogLevelDebug
	defaultFrontendLevel = gpss.LogLevelInfo
	defaultProgramName   = gpss.ProgramNameLogServiceTest
	maxBufferSize        = 1 << 16
)

const (
	comma   = ","
	newLine = "\n"
)

var (
	logHeader         = []byte("timestamp,pid,level,message\n")
	progressLogHeader = []byte("timestamp,pid,batch_id,start_time,end_time,total_byte,speed,total_read_count,inserted_rows,rejected_rows,total_rows\n")
	pid               = strconv.Itoa(os.Getpid())
)

// LoggerOption represents the log option
type LoggerOption struct {
	ProgramName            string // program name to generate log
	Dir                    string // directory log locates in
	BackendLevel           string // backend level(usually for file log, default: info)
	FrontendLevel          string // frontend level(usually for stdout, default: warning)
	EnableFrontendCSVLog   bool   // when false, frontend log use prettyFormatter formatter
	EnableFrontendLogColor bool   // When use prettyFormatter, enable log color

	diableRotate bool // internal use for test, disbale rotate when not needed
}

func (option *LoggerOption) rotate() bool {
	return !option.diableRotate
}

func disableRotate(option *LoggerOption) *LoggerOption {
	option.diableRotate = true
	return option
}

// NewLogger return a logger
func NewLogger(option *LoggerOption) (logger *logrus.Logger, err error) {
	bLevel, fLevel, err := getLogLevel(option.BackendLevel, option.FrontendLevel)
	if nil != err {
		return
	}
	fd, created := createLogFile(option.ProgramName, option.Dir)
	logger = logrus.New()
	logger.SetOutput(fd)
	logger.SetLevel(bLevel)
	logger.SetFormatter(newCSVFormatter(false, true))
	frontHook := newfrontEndHook(fLevel)

	if !option.EnableFrontendCSVLog {
		frontHook.SetFormatter(&prettyFormatter{
			EnableColor: option.EnableFrontendLogColor,
		})
	}

	logger.AddHook(frontHook)
	if option.rotate() {
		goRotateLogger(logger, syscall.SIGUSR2, option.Dir, option.ProgramName)
	}
	if created {
		_, err = fd.Write(logHeader)
	}
	return
}

// ProgressLoggerOption option for progress logger
type ProgressLoggerOption struct {
	ProgramName string // program name to generate log
	Dir         string // directory log locates in
}

// NewProgressLogger returns a proress logger
func NewProgressLogger(option *ProgressLoggerOption) (logger *logrus.Logger, err error) {
	defer func() { err = util.ErrWrap(err, "NewProgressLogger failed") }()
	fd, created := createLogFile(option.ProgramName, option.Dir)
	if created {
		_, err = fd.Write(progressLogHeader)
	}
	if nil != err {
		return
	}
	logger = logrus.New()
	logger.SetOutput(fd)
	logger.SetLevel(logrus.DebugLevel)
	logger.SetFormatter(newCSVFormatter(true, false))
	goRotateLogger(logger, syscall.SIGUSR1, option.Dir, option.ProgramName)
	return
}

func getLogLevel(backendLevel string, frontendLevel string) (bLevel, fLevel logrus.Level, err error) {
	if "" == backendLevel {
		backendLevel = defaultBackendLevel
	}
	if "" == frontendLevel {
		frontendLevel = defaultFrontendLevel
	}
	if bLevel, err = logrus.ParseLevel(backendLevel); nil != err {
		return
	}
	fLevel, err = logrus.ParseLevel(frontendLevel)
	return
}

// rotate and close output
func goRotateLogger(logger *logrus.Logger, sig syscall.Signal, dir string, programName string) {
	go func() {
		var sigChannel = make(chan os.Signal, 1)
		signal.Notify(sigChannel, sig)
		for got := range sigChannel {
			switch got {
			case sig:
				oldFd := logger.Out
				fd, created := createLogFile(programName, dir)
				logger.SetOutput(fd)
				closeLoggerOutput(oldFd)
				if created {
					if _, err := fd.Write(logHeader); nil != err {
						fmt.Printf("%s log file rotate, write header got error: %v\n", programName, err)
					}
				}
				fmt.Printf("%s log file rotate at %s\n", programName, time.Now().Format(gpss.DateTimeFormat))
			default:
			}
		}
	}()
}

// close the logger's output
func closeLoggerOutput(out io.Writer) {
	if nil == out {
		return
	}
	if fd, ok := out.(*os.File); ok {
		fd.Close()
	}
}

func createLogFile(programName string, dir string) (fd *os.File, created bool) {
	fullPath := createDirAndGetPath(programName, dir)
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		created = true
	}
	fd, err := os.OpenFile(fullPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		panic(err)
	}
	return fd, created
}

// createDirAndGetPath create dir and returns the full path of log file
func createDirAndGetPath(programName string, dir string) string {
	dir = createLogDirectory(dir)
	fullPath := getFullPath(programName, dir)
	return fullPath
}

// create log directory, if failed, program will exit
func createLogDirectory(dir string) string {
	dir = getDir(dir)
	if err := os.MkdirAll(dir, 0755); nil != err {
		panic(err)
	}
	return dir
}

func getDir(dir string) string {
	if "" == dir {
		dir = getDefaultDirectory()
	}
	return dir
}

func getDefaultDirectory() string {
	user, err := user.Current()
	if err != nil {
		panic(err)
	}
	homedir := user.HomeDir
	return homedir + gpAdminLogs
}

// getFullPath returns the full path of log file based on  programName and dir
func getFullPath(programName string, dir string) string {
	dir = getDir(dir)
	logName := getLogName(programName)
	fullPath := path.Join(dir, logName)
	return fullPath
}

// {programNmae}_{date}.log
func getLogName(programName string) string {
	date := time.Now().Format(gpss.DateFormat)
	if "" == programName {
		programName = defaultProgramName
	}
	return fmt.Sprintf("%s_%s.log", programName, date)
}

func newfrontEndHook(level logrus.Level) *frontEndHook {
	return &frontEndHook{
		out:    os.Stdout,
		levels: logrus.AllLevels[:level+1],
	}
}

// frontEndHook is the hook to output to stdout
type frontEndHook struct {
	levels    []logrus.Level
	out       io.Writer
	formatter logrus.Formatter
}

// Levels define log levels
func (f *frontEndHook) Levels() []logrus.Level {
	return f.levels
}

func (f *frontEndHook) SetFormatter(formatter logrus.Formatter) {
	f.formatter = formatter
}

// Fire handles the entry
func (f *frontEndHook) Fire(entry *logrus.Entry) error {
	if f.formatter != nil {
		logContent, err := f.formatter.Format(entry)
		if err != nil {
			return err
		}
		_, err = f.out.Write(logContent)
		return err
	} else {
		var buf strings.Builder
		timestamp := entry.Time.Format(gpss.DateTimeStampFormat)
		buf.WriteString(timestamp)
		buf.WriteString(comma)
		buf.WriteString(pid)
		buf.WriteString(comma)
		buf.WriteString(entry.Level.String())
		buf.WriteString(comma)
		buf.WriteString(entry.Message)
		buf.WriteString(newLine)
		_, err := f.out.Write([]byte(buf.String()))
		return err
	}
}

// csvFormatter for customer
type csvFormatter struct {
	csvw      *csv.Writer
	buf       *bytes.Buffer
	w         io.Writer
	split     bool // split entry message by ","
	withLevel bool
}

func newCSVFormatter(split bool, withLevel bool) *csvFormatter {
	csvw, buf := newBufAndCSVWriter()
	return &csvFormatter{
		csvw:      csvw,
		buf:       buf,
		split:     split,
		withLevel: withLevel,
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
	// TODO enable fields
	var line = []string{timestamp, pid}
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
