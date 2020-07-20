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
log compoennt

	* output
		* output to file default debug level
		* output to stdout default info level

	* rotate
		handle siguser2 signal to rotate log file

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

var (
	logHeader         = []byte("timestamp,pid,level,message\n")
	progressLogHeader = []byte("timestamp,pid,level,batch_id,start_time,end_time,total_byte,speed,total_read_count,inserted_rows, rejected_rows\n")
	pid               = strconv.Itoa(os.Getpid())
	Glogger           *logrus.Logger
)

// LoggerOption represents the log option
type LoggerOption struct {
	ProgramName   string // program name to generate log
	Dir           string // directory log locates in
	BackendLevel  string // backend level(usually for file log, default: info)
	FrontendLevel string // frontend level(usually for stdout, default: warning)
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
	logger.SetFormatter(newCSVFormatter(false))
	logger.AddHook(newFrontEndHook(fLevel))
	goRotateLogger(logger, option.Dir, option.ProgramName)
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
	logger.SetFormatter(newCSVFormatter(true))
	return
}

// NewTestLogger returns a logger with stderr output, only for tests which do not care about output.
func NewTestLogger() *logrus.Logger {
	return logrus.New()
}

// GetLogFullPath returns the full path of log file based on  programName and dir
func GetLogFullPath(programName string, dir string) string {
	dir = createLogDirectory(dir)
	logName := getLogName(programName)
	fullPath := path.Join(dir, logName)
	return fullPath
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
func goRotateLogger(logger *logrus.Logger, dir string, programName string) {
	go func() {
		var sigChannel = make(chan os.Signal, 1)
		signal.Notify(sigChannel, syscall.SIGUSR2)
		for sig := range sigChannel {
			switch sig {
			case syscall.SIGUSR2:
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
	fullPath := GetLogFullPath(programName, dir)
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		created = true
	}
	fd, err := os.OpenFile(fullPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		panic(err)
	}
	return fd, created
}

// create log directory, if failed, program will exit
func createLogDirectory(dir string) string {
	if "" == dir {
		dir = getDefaultDirectory()
	}
	if err := os.MkdirAll(dir, 0755); nil != err {
		panic(err)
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

// {programNmae}_{date}.log
func getLogName(programName string) string {
	date := time.Now().Format(gpss.DateFormat)
	if "" == programName {
		programName = defaultProgramName
	}
	return fmt.Sprintf("%s_%s.log", programName, date)
}

func newFrontEndHook(level logrus.Level) *FrontEndHook {
	return &FrontEndHook{
		csvw:   os.Stdout,
		levels: logrus.AllLevels[:level+1],
	}
}

// FrontEndHook is the hook to output to stdout
type FrontEndHook struct {
	levels []logrus.Level
	csvw   io.Writer
}

// Levels define log levels
func (f *FrontEndHook) Levels() []logrus.Level {
	return f.levels
}

// Fire handles the entry
func (f *FrontEndHook) Fire(entry *logrus.Entry) error {
	line, err := entry.String()
	if err != nil {
		return err
	}
	_, err = f.csvw.Write([]byte(line))
	return err
}

// csvFormatter for customer
type csvFormatter struct {
	csvw  *csv.Writer
	buf   *bytes.Buffer
	w     io.Writer
	split bool // split entry message by ","
}

func newCSVFormatter(split bool) *csvFormatter {
	csvw, buf := newBufAndCSVWriter()
	return &csvFormatter{
		csvw:  csvw,
		buf:   buf,
		split: split,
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
	var line = []string{timestamp, pid, entry.Level.String()}
	if c.split {
		line = append(line, strings.Split(entry.Message, ",")...)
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
