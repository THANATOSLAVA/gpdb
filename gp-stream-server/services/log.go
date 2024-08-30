package services

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"os/user"
	"path"
	"strconv"
	"strings"
	"sync"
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
		set by user, default is {ProgramName}_{timestamp}.log
		ex: gpss_23-04-17_162400.942.log

	* default location
		~/gpAdminLogs/gpss_20230412.024259.69351.log

*/

const (
	gpAdminLogs          = "/gpAdminLogs"
	defaultBackendLevel  = gpss.LogLevelDebug
	defaultFrontendLevel = gpss.LogLevelInfo
	defaultProgramName   = gpss.ProgramNameLogServiceTest
	maxBufferSize        = 1 << 16
	maxJobIdLengthInLog  = 8
	LogFieldJobId        = "jobId"
)

const (
	comma        = ","
	newLine      = "\n"
	rotateDaily  = "Daily"
	rotateHourly = "Hourly"
)

var (
	_ gpss.Logger = (*RotatableLogger)(nil)
	_ gpss.Logger = (*JobLogger)(nil)

	LogHeader          = []byte("timestamp,pid,level,message\n")
	LogHeaderWithJobId = []byte("timestamp,job_id,pid,level,message\n")
	ProgressLogHeader  = []byte("timestamp,pid,batch_id,start_time,end_time,total_byte,speed,total_read_count,inserted_rows,rejected_rows,total_rows\n")
	pid                = strconv.Itoa(os.Getpid())

	Now                = time.Now
	TimeRotatePolicies = map[string]func() time.Duration{
		rotateDaily: func() time.Duration {
			now := Now()
			tomorrow := now.Add(24 * time.Hour)
			nextRotate := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 0, 0, 0, 0, tomorrow.Location())
			return nextRotate.Sub(now)
		},
		rotateHourly: func() time.Duration {
			now := Now()
			nextRotate := now.Add(time.Hour).Truncate(time.Hour)
			return nextRotate.Sub(now)
		},
	}
)

// RotatableLogger is the default implementation of Logger
type RotatableLogger struct {
	*logrus.Logger
	mu               sync.Mutex
	closed           bool
	dir              string
	name             string
	dateSuffixFormat string
	rotateOnce       sync.Once
	stopRotate       func()
	header           []byte
}

func (cl *RotatableLogger) CloseLogger() {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if cl.closed {
		return
	}
	// close the file descriptor
	if file, ok := cl.Logger.Out.(*os.File); ok && file != os.Stdout {
		if err := file.Close(); err != nil {
			gpss.Glogger.Errorf("error close log file:%s, err:%v", file.Name(), err)
		}
	}
	// stop the rotate goroutine
	if cl.stopRotate != nil {
		cl.stopRotate()
	}
	cl.closed = true
}

type RotateOptions struct {
	// RotateSignal is the signal which indicates the logger should perform a rotation operation
	RotateSignal syscall.Signal
	// TimeRotatePolicy is the time policy to perform a rotation operation, such as "Daily" or "Hourly", see TimeRotatePolicies
	TimeRotatePolicy string
}

// Rotate rotates the logger to a new output and close the old output
func (cl *RotatableLogger) Rotate(options RotateOptions) {
	cl.rotateOnce.Do(func() {
		ctx, stopRotate := context.WithCancel(context.Background())
		cl.mu.Lock()
		cl.stopRotate = stopRotate
		cl.mu.Unlock()

		var signalChannel = make(chan os.Signal, 1)
		signal.Notify(signalChannel, options.RotateSignal)

		var timer *time.Timer

		var timeChannel <-chan time.Time
		if options.TimeRotatePolicy != "" {
			timer = time.NewTimer(TimeRotatePolicies[options.TimeRotatePolicy]())
			defer timer.Stop()
			timeChannel = timer.C
		}

		for {
			shouldRotate := false
			select {
			case s := <-signalChannel:
				if s == options.RotateSignal {
					shouldRotate = true
				}
			case <-timeChannel:
				shouldRotate = true
				timer.Reset(TimeRotatePolicies[options.TimeRotatePolicy]())
			case <-ctx.Done():
				fmt.Printf("log rotate goroutine exit, logger: %s\n", cl.name)
				return
			}
			if shouldRotate {
				oldFd := cl.Logger.Out
				fd, created := CreateLogFile(cl.name, cl.dir, cl.dateSuffixFormat)
				cl.mu.Lock()
				cl.SetOutput(fd)
				cl.mu.Unlock()
				closeLoggerOutput(oldFd)
				if created {
					if _, err := fd.Write(cl.header); err != nil {
						fmt.Printf("%s log file rotate, write header got error: %v\n", cl.name, err)
					}
				}
				fmt.Printf("%s log file rotate at %s\n", cl.name, time.Now().Format(gpss.DateTimeFormat))
			}
		}
	})
}

// JobLogger is an implementation of Logger with delegation pattern
// We should use it like this:
//
//	type MyStruct struct {
//		JobLogger
//	}
//
// If JobLogger.logger is not nil, it will add a LogFieldJobId field and then delegate to JobLogger.logger
// If JobLogger.logger is nil, it will add a LogFieldJobId field and then delegate to Glogger
type JobLogger struct {
	logger gpss.Logger
	jobId  string
}

func (jobLogger *JobLogger) GetLogger() gpss.Logger {
	return jobLogger.logger
}

func (jobLogger *JobLogger) GetLoggerJobId() string {
	return jobLogger.jobId
}

func (jobLogger *JobLogger) SetLogger(logger gpss.Logger) {
	if logger == nil {
		return
	}
	// if logger is an JobLogger, copy JobLogger's logger and jobId
	if l, ok := logger.(interface {
		GetLogger() gpss.Logger
		GetLoggerJobId() string
	}); ok {
		jobLogger.logger = l.GetLogger()
		jobLogger.jobId = l.GetLoggerJobId()
	} else {
		jobLogger.logger = logger
	}
}

func (jobLogger *JobLogger) SetLoggerJobId(jobId string) {
	if len(jobId) > maxJobIdLengthInLog {
		jobId = jobId[:maxJobIdLengthInLog]
	}
	jobLogger.jobId = jobId
}

func (jobLogger *JobLogger) CloseLogger() {
	// never close the global logger
	if jobLogger == nil || jobLogger.logger == nil || jobLogger.logger == gpss.Glogger {
		return
	}
	jobLogger.logger.CloseLogger()
}

func (jobLogger *JobLogger) NewContextWithLogger(parent context.Context) context.Context {
	return context.WithValue(parent, keyOfLogger, jobLogger)
}

func (jobLogger *JobLogger) WithField(key string, value interface{}) *logrus.Entry {
	return jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).WithField(key, value)
}

func (jobLogger *JobLogger) WithFields(fields logrus.Fields) *logrus.Entry {
	return jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).WithFields(fields)
}

func (jobLogger *JobLogger) WithError(err error) *logrus.Entry {
	return jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).WithError(err)
}

func (jobLogger *JobLogger) Debugf(format string, args ...interface{}) {
	// take care: we must use spread operator "..." to unpack the args, otherwise it'll be treated as a single array arg
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Debugf(format, args...)
}

func (jobLogger *JobLogger) Infof(format string, args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Infof(format, args...)
}

func (jobLogger *JobLogger) Printf(format string, args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Printf(format, args...)
}

func (jobLogger *JobLogger) Warnf(format string, args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Warnf(format, args...)
}

func (jobLogger *JobLogger) Warningf(format string, args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Warningf(format, args...)
}

func (jobLogger *JobLogger) Errorf(format string, args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Errorf(format, args...)
}

func (jobLogger *JobLogger) Fatalf(format string, args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Fatalf(format, args...)
}

func (jobLogger *JobLogger) Panicf(format string, args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Panicf(format, args...)
}

func (jobLogger *JobLogger) Debug(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Debug(args...)
}

func (jobLogger *JobLogger) Info(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Info(args...)
}

func (jobLogger *JobLogger) Print(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Print(args...)
}

func (jobLogger *JobLogger) Warn(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Warn(args...)
}

func (jobLogger *JobLogger) Warning(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Warning(args...)
}

func (jobLogger *JobLogger) Error(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Error(args...)
}

func (jobLogger *JobLogger) Fatal(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Fatal(args...)
}

func (jobLogger *JobLogger) Panic(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Panic(args...)
}

func (jobLogger *JobLogger) Debugln(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Debugln(args...)
}

func (jobLogger *JobLogger) Infoln(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Infoln(args...)
}

func (jobLogger *JobLogger) Println(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Println(args...)
}

func (jobLogger *JobLogger) Warnln(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Warnln(args...)
}

func (jobLogger *JobLogger) Warningln(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Warningln(args...)
}

func (jobLogger *JobLogger) Errorln(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Errorln(args...)
}

func (jobLogger *JobLogger) Fatalln(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Fatalln(args...)
}

func (jobLogger *JobLogger) Panicln(args ...interface{}) {
	jobLogger.effective().WithField(LogFieldJobId, jobLogger.jobId).Panicln(args...)
}

func (jobLogger *JobLogger) effective() gpss.Logger {
	if jobLogger.logger == nil {
		return gpss.Glogger
	} else {
		return jobLogger.logger
	}
}

// LoggerOption represents the log option
type LoggerOption struct {
	ProgramName            string // program name to generate log
	Dir                    string // directory log locates in
	BackendLevel           string // backend level(usually for file log, default: info)
	FrontendLevel          string // frontend level(usually for stdout, default: warning)
	EnableFrontendCSVLog   bool   // when false, frontend log use prettyFormatter formatter
	EnableFrontendLogColor bool   // When use prettyFormatter, enable log color
	RotatePolicy           string
	DatetimeSuffixFormat   string
	IncludeFields          bool   // if IncludeFields is true, log will output services.KnownLogFieldNames in log
	Header                 []byte // header is the first line of log file, e.g. LogHeader / LogHeaderWithJobId / progressLogHeader

	disableRotate bool // internal use for test, disable rotate when not needed
}

func (option *LoggerOption) rotate() bool {
	return !option.disableRotate
}

func disableRotate(option *LoggerOption) *LoggerOption {
	option.disableRotate = true
	return option
}

// NewLogger return a logger
func NewLogger(option *LoggerOption) (_ gpss.Logger, err error) {
	bLevel, fLevel, err := getLogLevel(option.BackendLevel, option.FrontendLevel)
	if err != nil {
		return nil, err
	}

	datetimeSuffix := option.DatetimeSuffixFormat
	if datetimeSuffix == "" {
		datetimeSuffix = gpss.DateTimeStampForLogger
	}
	header := option.Header
	if header == nil {
		header = LogHeader
	}

	// If gpss is running in kubernetes, output the logs into stdout.
	fd, created := CreateLogFile(option.ProgramName, option.Dir, datetimeSuffix)
	logger := &RotatableLogger{
		Logger:           logrus.New(),
		dir:              option.Dir,
		name:             option.ProgramName,
		dateSuffixFormat: datetimeSuffix,
		header:           header,
	}
	logger.SetOutput(fd)
	logger.SetLevel(bLevel)
	logger.SetFormatter(newCSVFormatter(false, true, option.IncludeFields))

	// if gpss is running in daemon, don't enable frontend logs
	// if gpss is running in kubernetes, don't enable froutend logs anyway.
	if !gpss.RunAsDaemon() && !util.InsideKubernetesCluster() {
		frontHook := newFrontEndHook(fLevel)
		if !option.EnableFrontendCSVLog {
			frontHook.SetFormatter(&prettyFormatter{
				EnableColor: option.EnableFrontendLogColor, IncludeFields: option.IncludeFields,
			})
		}
		logger.AddHook(frontHook)
	}

	// start background rotate task
	if option.rotate() {
		go logger.Rotate(RotateOptions{RotateSignal: syscall.SIGUSR2, TimeRotatePolicy: option.RotatePolicy})
	}
	if created {
		_, err = fd.Write(header)
	}
	return logger, err
}

// NewProgressLogger returns a progress logger
// we will only create a progress log per job per day, and it will rotate daily automatically
func NewProgressLogger(option *LoggerOption) (_ gpss.Logger, err error) {
	defer func() { err = util.ErrWrap(err, "NewProgressLogger failed") }()

	datetimeSuffix := gpss.DateFormat
	fd, created := CreateLogFile(option.ProgramName, option.Dir, datetimeSuffix)
	if created {
		if _, err = fd.Write(ProgressLogHeader); err != nil {
			return nil, err
		}
	}

	logger := &RotatableLogger{
		Logger:           logrus.New(),
		dir:              option.Dir,
		name:             option.ProgramName,
		dateSuffixFormat: datetimeSuffix,
		header:           ProgressLogHeader,
	}
	logger.SetOutput(fd)
	logger.SetLevel(logrus.DebugLevel)
	logger.SetFormatter(newCSVFormatter(true, false, false))

	// start background rotate task to rotate progress log daily
	go logger.Rotate(RotateOptions{RotateSignal: syscall.SIGUSR1, TimeRotatePolicy: rotateDaily})
	return logger, nil
}

// NewJobLogger returns a job logger
func NewJobLogger(option *LoggerOption) (_ gpss.Logger, err error) {
	defer func() { err = util.ErrWrap(err, "NewJobLogger failed") }()
	backendLevel, frontendLevel, err := getLogLevel(option.BackendLevel, option.FrontendLevel)
	if nil != err {
		return
	}
	datetimeSuffix := gpss.DateTimeStampForLogger
	fd, created := CreateLogFile(option.ProgramName, option.Dir, datetimeSuffix)
	if created {
		if _, err = fd.Write(LogHeaderWithJobId); err != nil {
			return nil, err
		}
	}

	logger := &RotatableLogger{
		Logger:           logrus.New(),
		dir:              option.Dir,
		name:             option.ProgramName,
		dateSuffixFormat: datetimeSuffix,
		header:           LogHeaderWithJobId,
	}
	logger.SetOutput(fd)
	logger.SetLevel(backendLevel)
	logger.SetFormatter(newCSVFormatter(false, true, true))

	frontHook := newFrontEndHook(frontendLevel)
	if !option.EnableFrontendCSVLog {
		frontHook.SetFormatter(&prettyFormatter{
			EnableColor: option.EnableFrontendLogColor, IncludeFields: true,
		})
	}
	logger.AddHook(frontHook)

	// never rotate job logger
	return &JobLogger{logger: logger}, err
}

func getLogLevel(backendLevel string, frontendLevel string) (bLevel, fLevel logrus.Level, err error) {
	if backendLevel == "" {
		backendLevel = defaultBackendLevel
	}
	if frontendLevel == "" {
		frontendLevel = defaultFrontendLevel
	}
	if bLevel, err = logrus.ParseLevel(backendLevel); nil != err {
		return
	}
	fLevel, err = logrus.ParseLevel(frontendLevel)
	return
}

// close the logger's output
func closeLoggerOutput(out io.Writer) {
	if nil == out {
		return
	}
	if fd, ok := out.(*os.File); ok && fd != os.Stdout {
		fd.Close()
	}
}

// CreateLogFile creates the log file with name: <ProgramName>_<dateSuffix>.log
// if dateSuffixFormat equals to:
//  1. gpss.DateFormat -> <ProgramName>_20230412.log
//  2. gpss.DateTimeStampForLogger -> <ProgramName>_23-04-17_162400.942.log
func CreateLogFile(programName string, dir string, dateSuffixFormat string) (fd *os.File, created bool) {
	if util.InsideKubernetesCluster() {
		return os.Stdout, true
	}

	fullPath := createDirAndGetPath(programName, dir, dateSuffixFormat)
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
func createDirAndGetPath(programName string, dir string, dateSuffixFormat string) string {
	dir = createLogDirectory(dir)
	fullPath := getFullPath(programName, dir, dateSuffixFormat)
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
	if dir == "" {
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
func getFullPath(programName string, dir string, dateSuffixFormat string) string {
	dir = getDir(dir)
	logName := getLogName(programName, dateSuffixFormat)
	fullPath := path.Join(dir, logName)
	return fullPath
}

// {programName}_{dateSuffix}.log
func getLogName(programName string, dateSuffixFormat string) string {
	date := Now().Format(dateSuffixFormat)
	if programName == "" {
		programName = defaultProgramName
	}
	return fmt.Sprintf("%s_%s.log", programName, date)
}

func newFrontEndHook(level logrus.Level) *frontEndHook {
	return &frontEndHook{
		out:    os.Stdout,
		levels: logrus.AllLevels[:level+1],
	}
}

// frontEndHook is the hook to output to stdout
type frontEndHook struct {
	levels        []logrus.Level
	out           io.Writer
	formatter     logrus.Formatter
	includeFields bool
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
		if f.includeFields {
			for _, logField := range KnownLogFieldNames {
				if v, ok := entry.Data[logField]; ok {
					buf.WriteString(v.(string))
				} else {
					buf.WriteString(noneLogField)
				}
				buf.WriteString(comma)
			}
		}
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

type jobContextKey int

const (
	keyOfLogger jobContextKey = 1
	// add more key here if needed...
)

// ContextEffectiveLogger returns the effective logger under ctx context,
// if ctx has its logger, then return it, Otherwise return the default global logger
func ContextEffectiveLogger(ctx context.Context) gpss.Logger {
	value := ctx.Value(keyOfLogger)
	if value == nil {
		return gpss.Glogger
	} else {
		if logger, ok := value.(gpss.Logger); ok {
			return logger
		} else {
			panic("unsupported logger type in current context")
		}
	}
}
