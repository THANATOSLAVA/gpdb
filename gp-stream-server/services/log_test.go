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
	"syscall"
	"testing"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
)

const logTestDir = "/tmp/gpss_log_service_test"

var logCtx, _ = context.WithTimeout(context.Background(), 5*time.Minute)

func TestNewLogger(t *testing.T) {
	cases := []struct {
		dir string
	}{
		{""},
		{logTestDir},
	}
	for _, c := range cases {
		dir := c.dir
		file := services.GetFullPath(gpss.ProgramNameLogServiceTest, dir)
		removeFile(t, file)
		opts := services.DisableRotate(&services.LoggerOption{ProgramName: gpss.ProgramNameLogServiceTest, Dir: dir})
		logger, _ := services.NewLogger(opts)
		logger.Info("an info message")
		logger.Warn("a warning message")
		ctx, canl := context.WithTimeout(logCtx, 10*time.Second)
		fileExistsWithContext(ctx, t, file)
		removeFile(t, file)
		canl()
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
	if nil != err {
		t.Error(err)
	}
	logger.SetOutput(buf)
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
	file := services.GetFullPath("", "")
	fmt.Printf("CSV file: %v\n", file)
	removeFile(t, file)
}

var testMsg = []string{"1", "abc", "as", "abcdefghijklmnopqrstuvwxyz", strings.Repeat("A", 2<<15+2)}

func BenchmarkCSVFormatData(b *testing.B) {
	logger, _ := services.NewLogger(&services.LoggerOption{
		EnableFrontendCSVLog: true,
	})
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
	file := services.GetFullPath(programName, logTestDir)
	removeFile(t, file)

	// test if the first log file exists
	option := &services.LoggerOption{ProgramName: programName, Dir: logTestDir}
	logger, err := services.NewLogger(option)
	if err != nil {
		t.Fatalf("failed to new server logger: %v", err)
	}
	logger.Info("an info message")
	ctx, canl := context.WithTimeout(logCtx, 10*time.Second)
	defer canl()
	fileExistsWithContext(ctx, t, file)

	// rotate file
	newFile := moveFile(t, file)
	defer removeFile(t, newFile)
	rotateFile(t, "TestRotateServerLog")

	// check and teardown
	logger.Info("message in rotate file")
	ctx, canl = context.WithTimeout(logCtx, time.Minute)
	defer canl()
	fileExistsWithContext(ctx, t, file) // test if new file exists
	removeFile(t, file)                 // teardown

}

func TestRotateProgressLog(t *testing.T) {
	if os.Getenv("CALL_ROTATE") == "1" {
		sendSignal(t, syscall.SIGUSR1)
		return
	}

	// prepare
	programName := "progress_rotate_test"
	file := services.GetFullPath(programName, logTestDir)
	removeFile(t, file)

	// test if the first log file exists
	option := &services.ProgressLoggerOption{ProgramName: programName, Dir: logTestDir}
	logger, err := services.NewProgressLogger(option)
	if err != nil {
		t.Fatalf("failed to new progress logger: %v", err)
	}
	logger.Info("an info message")
	ctx, canl := context.WithTimeout(logCtx, 10*time.Second)
	defer canl()
	fileExistsWithContext(ctx, t, file)

	// rotate file
	newFile := moveFile(t, file)
	defer removeFile(t, newFile)
	rotateFile(t, "TestRotateProgressLog")

	// check and teardown
	logger.Info("message in rotate file")
	ctx, canl = context.WithTimeout(logCtx, time.Minute)
	defer canl()
	fileExistsWithContext(ctx, t, file) // test if new file exists
	removeFile(t, file)                 // teardown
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
