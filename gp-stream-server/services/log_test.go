package services_test

import (
	"bytes"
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

func TestNewLogger(t *testing.T) {
	cases := []struct {
		dir string
	}{
		{""},
		{"/tmp/gpss_log_test"},
	}
	for _, c := range cases {
		dir := c.dir
		file := services.GetLogFullPath(gpss.ProgramNameLogServiceTest, dir)
		err := os.RemoveAll(file)
		if nil != err {
			t.Fatalf("remove log failed: %v", err)
		}
		opts := &services.LoggerOption{ProgramName: gpss.ProgramNameLogServiceTest, Dir: dir}
		logger, _ := services.NewLogger(opts)
		logger.Info("an info message")
		logger.Warn("a warning message")
		_, err = os.Stat(file)
		if nil != err {
			t.Errorf("remove log failed: %v", err)
		}
	}
}

func TestRotateFile(t *testing.T) {
	if os.Getenv("CALL_ROTATE") == "1" {
		sendSignal(t)
		return
	}

	// test if the first log file exists
	programName := "rotate_test"
	dir := "/tmp/gpss_log_rotate_test/"
	file := services.GetLogFullPath(programName, dir)
	os.Remove(file)
	option := &services.LoggerOption{ProgramName: programName, Dir: dir}
	logger, _ := services.NewLogger(option)
	logger.Info("an info message")
	_, err := os.Stat(file)
	if err != nil {
		t.Fatalf("failed to stat file: %v, err: %v", file, err)
	}

	// move file to file.old
	oldFile := file + ".old"
	err = os.Rename(file, oldFile)
	if err != nil {
		t.Fatalf("failed to move file: %v, err: %v", file, err)
	}

	// rotate the file
	pid := os.Getpid()
	processMsg := fmt.Sprintf("ROTATE_PID=%v", pid)
	cmd := exec.Command(os.Args[0], "-test.run=TestRotateFile")
	cmd.Env = append(os.Environ(), "CALL_ROTATE=1", processMsg)
	err = cmd.Run()
	if err != nil {
		t.Fatalf("process ran with error: %v", err)
	}

	time.Sleep(5 * time.Second) // wait rotate
	logger.Info("message in rotate file")

	// test if new file exists
	_, err = os.Stat(file)
	if err != nil {
		t.Fatalf("failed to stat file: %v, err: %v", file, err)
	}
}

func sendSignal(t *testing.T) {
	rpid, err := strconv.Atoi(os.Getenv("ROTATE_PID"))
	if err != nil {
		t.Fatalf("failed to get pid, error: %v", err)
	}
	process, err := os.FindProcess(rpid)
	if err != nil {
		t.Fatalf("failed to find process, error: %v", err)
	}
	err = process.Signal(syscall.SIGUSR2)
	if err != nil {
		t.Fatalf("failed to send signal to process, error: %v", err)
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
	logger, _ := services.NewLogger(&services.LoggerOption{})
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
	t.Log(r)
}

var testMsg = []string{"1", "abc", "as", "abcdefghijklmnopqrstuvwxyz", strings.Repeat("A", 2<<15+2)}

func BenchmarkCSVFormatData(b *testing.B) {
	logger, _ := services.NewLogger(&services.LoggerOption{})
	for i := 0; i < b.N; i++ {
		logger.Info(testMsg[i%4])
		if i%3000 == 0 {
			logger.Info(testMsg[4])
		}
	}
}
