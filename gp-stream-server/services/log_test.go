package services_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
)

const logTestDir = "/tmp/gpss_log_service_test"

var logCtx, _ = context.WithTimeout(context.Background(), 5*time.Minute)

var servicesNowMutex sync.Mutex

func TestNewLogger(t *testing.T) {
	cases := []struct {
		dir string
	}{
		{""},
		{logTestDir},
	}
	for _, c := range cases {
		dir := c.dir
		opts := services.DisableRotate(&services.LoggerOption{ProgramName: gpss.ProgramNameLogServiceTest, Dir: dir})
		logger, _ := services.NewLogger(opts)
		file := logger.(*services.RotatableLogger).Out.(*os.File).Name()

		logger.Info("an info message")
		logger.Warn("a warning message")
		ctx, canl := context.WithTimeout(logCtx, 10*time.Second)
		fileExistsWithContext(ctx, t, file)
		removeFile(t, file)
		canl()
		logger.CloseLogger()
	}
}

func TestCSVFormat(t *testing.T) {
	cases := []struct {
		msg string
	}{
		{`aaa,bbb,ccc`},
		{`"aaa",bbb,ccc`},
		{`"aaa","bbb",ccc`},
		{`"aaa","bbb","ccc"`},
		{"aaa,\"bb\nb\",ccc"},
		{"aaa,\"bb\nb\nb\",ccc"},
	}
	var buf = &bytes.Buffer{}
	option := services.DisableRotate(&services.LoggerOption{
		EnableFrontendCSVLog: true,
	})
	logger, err := services.NewLogger(option)
	defer logger.CloseLogger()
	if nil != err {
		t.Error(err)
	}
	logger.(*services.RotatableLogger).SetOutput(buf)
	for _, c := range cases {
		logger.Info(c.msg)
	}
	r, err := csv.NewReader(buf).ReadAll()
	if nil != err {
		t.Error(err)
	}
	if len(cases) != len(r) {
		t.Errorf("msg do not match")
	}
	file := services.GetFullPath("", "", gpss.DateFormat)
	fmt.Printf("CSV file: %v\n", file)
	removeFile(t, file)
}

var testMsg = []string{"1", "abc", "as", "abcdefghijklmnopqrstuvwxyz", strings.Repeat("A", 2<<15+2)}

func BenchmarkCSVFormatData(b *testing.B) {
	logger, _ := services.NewLogger(&services.LoggerOption{
		EnableFrontendCSVLog: true,
	})
	defer logger.CloseLogger()
	for i := 0; i < b.N; i++ {
		logger.Info(testMsg[i%4])
		if i%3000 == 0 {
			logger.Info(testMsg[4])
		}
	}
}

func BenchmarkPrettyFormatData(b *testing.B) {
	logger, _ := services.NewLogger(&services.LoggerOption{
		EnableFrontendCSVLog: false,
	})
	defer logger.CloseLogger()
	for i := 0; i < b.N; i++ {
		logger.Info(testMsg[i%4])
		if i%3000 == 0 {
			logger.Info(testMsg[4])
		}
	}
}

func TestRotateServerLog(t *testing.T) {
	if os.Getenv("CALL_ROTATE") == "1" {
		sendSignal(t, syscall.SIGUSR2)
		return
	}

	// prepare
	programName := "gpss_rotate_test"

	// test if the first log file exists
	option := &services.LoggerOption{ProgramName: programName, Dir: logTestDir}
	logger, err := services.NewLogger(option)
	if err != nil {
		t.Fatalf("failed to new server logger: %v", err)
	}
	defer logger.CloseLogger()

	file := logger.(*services.RotatableLogger).Out.(*os.File).Name()
	logger.Info("an info message")
	ctx, cancel := context.WithTimeout(logCtx, 10*time.Second)
	defer cancel()
	fileExistsWithContext(ctx, t, file)

	// rotate file
	newFile := moveFile(t, file)
	defer removeFile(t, newFile)
	rotateFile(t, "TestRotateServerLog")
	// wait for 1 seconds to ensure rotate is finished...
	time.Sleep(1 * time.Second)

	// check and teardown
	logger.Info("message in rotate file")
	ctx, cancel = context.WithTimeout(logCtx, time.Minute)
	defer cancel()
	file = logger.(*services.RotatableLogger).Out.(*os.File).Name()
	fileExistsWithContext(ctx, t, file) // test if new file exists
	removeFile(t, file)                 // teardown

}

func TestRotateProgressLog(t *testing.T) {
	servicesNowMutex.Lock()
	defer servicesNowMutex.Unlock()
	if os.Getenv("CALL_ROTATE") == "1" {
		sendSignal(t, syscall.SIGUSR1)
		return
	}

	// prepare
	programName := "progress_rotate_test"

	// test if the first log file exists
	option := &services.LoggerOption{ProgramName: programName, Dir: logTestDir}
	logger, err := services.NewProgressLogger(option)
	if err != nil {
		t.Fatalf("failed to new progress logger: %v", err)
	}
	defer func() {
		logger.CloseLogger()
		// wait rotate goroutine quit to avoid data race in next test...
		time.Sleep(5 * time.Second)
	}()

	file := logger.(*services.RotatableLogger).Out.(*os.File).Name()
	logger.Info("an info message")
	ctx, canl := context.WithTimeout(logCtx, 10*time.Second)
	defer canl()
	fileExistsWithContext(ctx, t, file)

	// rotate file
	newFile := moveFile(t, file)
	defer removeFile(t, newFile)
	rotateFile(t, "TestRotateProgressLog")
	time.Sleep(1 * time.Second)

	// check and teardown
	logger.Info("message in rotate file")
	ctx, canl = context.WithTimeout(logCtx, time.Minute)
	defer canl()
	file = logger.(*services.RotatableLogger).Out.(*os.File).Name()
	fileExistsWithContext(ctx, t, file) // test if new file exists
	removeFile(t, file)                 // teardown
}

func TestRotateByTimePolicy(t *testing.T) {
	servicesNowMutex.Lock()
	defer servicesNowMutex.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const twoSecondsPolicy = "two-seconds"

	now := parseTimeString("2020-10-01 13:01:02")
	var mu sync.Mutex
	services.TimeRotatePolicies[twoSecondsPolicy] = func() time.Duration {
		return 2 * time.Second
	}
	services.Now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	loggerOptions := &services.LoggerOption{}
	loggerOptions.Dir = "/tmp"
	loggerOptions.BackendLevel = "debug"
	loggerOptions.FrontendLevel = "debug"
	loggerOptions.ProgramName = "rotate-test"
	// prevent the async rotate in services.NewLogger because we want to test services.RotateLogger() directly
	logger, err := services.NewLogger(services.DisableRotate(loggerOptions))
	if err != nil {
		t.Errorf("error create logger,err:%v", err)
		return
	}

	// simulate time moving forward
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				mu.Lock()
				now = now.Add(time.Second)
				mu.Unlock()
			case <-ctx.Done():
				return
			}
		}
	}()

	go func() {
		time.Sleep(5500 * time.Millisecond)
		logger.CloseLogger()
	}()
	logger.(*services.RotatableLogger).Rotate(services.RotateOptions{RotateSignal: syscall.SIGUSR2, TimeRotatePolicy: twoSecondsPolicy})

	expectedLogs := []string{
		"/tmp/rotate-test_20-10-01_130102.000.log",
		"/tmp/rotate-test_20-10-01_130103.000.log",
		"/tmp/rotate-test_20-10-01_130104.000.log",
		"/tmp/rotate-test_20-10-01_130105.000.log",
		"/tmp/rotate-test_20-10-01_130106.000.log",
	}
	count := 0
	for _, log := range expectedLogs {
		if _, err := os.Stat(log); errors.Is(err, os.ErrNotExist) {
			t.Logf("log file:%s does not exist!", log)
		} else {
			count++
			os.Remove(log)
		}
	}
	assert.True(t, count == 3)
}

func TestDailyRotatePolicy(t *testing.T) {
	servicesNowMutex.Lock()
	defer servicesNowMutex.Unlock()
	cases := []struct {
		now                string
		expectedRotateTime string
	}{
		{"2020-10-01 13:01:02", "2020-10-02 00:00:00"},
		{"2020-10-31 00:00:00", "2020-11-01 00:00:00"},
		{"2020-10-31 11:02:04", "2020-11-01 00:00:00"},
		{"2020-12-31 11:02:04", "2021-01-01 00:00:00"},
	}

	for _, c := range cases {
		services.Now = func() time.Time {
			return parseTimeString(c.now)
		}
		calculated := services.TimeRotatePolicies["Daily"]()
		expected := parseTimeString(c.expectedRotateTime).Sub(services.Now())
		if calculated != expected {
			t.Errorf("calculate daily rotate duration error, current:%v, expected:%v", calculated, expected)
		}
	}
}

func TestHourlyRotatePolicy(t *testing.T) {
	servicesNowMutex.Lock()
	defer servicesNowMutex.Unlock()
	cases := []struct {
		now                string
		expectedRotateTime string
	}{
		{"2020-10-01 13:01:02", "2020-10-01 14:00:00"},
		{"2020-10-31 00:00:00", "2020-10-31 01:00:00"},
		{"2020-10-31 23:02:04", "2020-11-01 00:00:00"},
		{"2020-12-31 23:02:04", "2021-01-01 00:00:00"},
	}

	for _, c := range cases {
		services.Now = func() time.Time {
			return parseTimeString(c.now)
		}
		calculated := services.TimeRotatePolicies["Hourly"]()
		expected := parseTimeString(c.expectedRotateTime).Sub(services.Now())
		if calculated != expected {
			t.Errorf("calculate hourly rotate duration error, current:%v, expected:%v", calculated, expected)
			return
		}
	}
}

func TestJobLogger(t *testing.T) {
	servicesNowMutex.Lock()
	defer servicesNowMutex.Unlock()
	loggerOptions := &services.LoggerOption{}
	loggerOptions.Dir = "/tmp"
	loggerOptions.BackendLevel = "debug"
	loggerOptions.FrontendLevel = "debug"
	loggerOptions.ProgramName = "job-logger-test"
	logger, err := services.NewJobLogger(loggerOptions)
	if err != nil {
		t.Errorf("error create logger,err:%v", err)
		return
	}
	logger.(*services.JobLogger).SetLoggerJobId("test-job-12345678")
	defer logger.CloseLogger()

	copy := services.JobLogger{}
	copy.SetLogger(logger)
	assert.True(t, copy.GetLogger() == logger.(*services.JobLogger).GetLogger())
	assert.True(t, copy.GetLoggerJobId() == logger.(*services.JobLogger).GetLoggerJobId())
	defer copy.CloseLogger()

	ctx := context.Background()
	ctx = logger.(*services.JobLogger).NewContextWithLogger(ctx)
	assert.True(t, services.ContextEffectiveLogger(ctx) == logger)

	logger.WithField(services.LogFieldJobId, "abcd").Info("0")
	logger.WithError(errors.New("err")).Errorf("1")
	logger.WithFields(map[string]interface{}{services.LogFieldJobId: "abcd"}).Info("2")

	logger.Debugf("a")
	logger.Infof("b")
	logger.Printf("c")
	logger.Warnf("d")
	logger.Warningf("e")
	logger.Errorf("f")
	//logger.Fatalf("g")
	//logger.Panicf("h")
	logger.Debug("i")
	logger.Info("j")
	logger.Print("k")
	logger.Warn("l")
	logger.Warning("m")
	logger.Error("n")
	//logger.Fatal("o")
	//logger.Panic("p")
	logger.Debugln("q")
	logger.Infoln("r")
	logger.Println("s")
	logger.Warnln("t")
	logger.Warningln("u")
	logger.Errorln("v")

	//logger.Fatalln("w")
	//logger.Panicln("x")
}

func TestForKubernetes(t *testing.T) {
	os.Setenv("KUBERNETES_SERVICE_HOST", "localhost")
	os.Setenv("KUBERNETES_SERVICE_PORT", "1234")

	fd, isCreated := services.CreateLogFile("kubernetes", "/tmp", "test")
	assert.True(t, isCreated)
	assert.True(t, fd == os.Stdout)

	os.Unsetenv("KUBERNETES_SERVICE_HOST")
	os.Unsetenv("KUBERNETES_SERVICE_PORT")
	fd, isCreated = services.CreateLogFile("kubernetes", "/tmp", "test")
	assert.True(t, isCreated)
	assert.True(t, fd != os.Stdout)
}

func parseTimeString(s string) time.Time {
	datetime, _ := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	return datetime
}

func removeFile(t *testing.T, file string) {
	err := os.Remove(file)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("failed to remove file: %v\n", file)
	}
}

func fileExistsWithContext(ctx context.Context, t *testing.T, file string) {
	var err error
	for {
		select {
		case <-ctx.Done():
			break
		default:
			err = fileExists(file)
		}
		if !os.IsNotExist(err) {
			break
		}
	}
	if err != nil {
		t.Fatalf("failed to stat file: %v, err: %v", file, err)
	}
}

func fileExists(file string) error {
	_, err := os.Stat(file)
	return err
}

func moveFile(t *testing.T, file string) (newFile string) {
	fileExistsWithContext(logCtx, t, file)
	// move file to file.old
	newFile = file + ".old"
	err := os.Rename(file, newFile)
	if err != nil {
		t.Fatalf("failed to rename file: %v, err: %v", file, err)
	}
	return
}

func rotateFile(t *testing.T, function string) {
	// rotate the file
	pid := os.Getpid()
	processMsg := fmt.Sprintf("ROTATE_PID=%v", pid)
	cmd := exec.Command(os.Args[0], "-test.run="+function)
	cmd.Env = append(os.Environ(), "CALL_ROTATE=1", processMsg)
	err := cmd.Run()
	if err != nil {
		t.Fatalf("rotateFile run with error: %v", err)
	}
}

func sendSignal(t *testing.T, signal syscall.Signal) {
	rpid, err := strconv.Atoi(os.Getenv("ROTATE_PID"))
	if err != nil {
		t.Fatalf("failed to get pid, error: %v", err)
	}
	process, err := os.FindProcess(rpid)
	if err != nil {
		t.Fatalf("failed to find process, error: %v", err)
	}
	err = process.Signal(signal)
	if err != nil {
		t.Fatalf("failed to send signal to process, error: %v", err)
	}
}
