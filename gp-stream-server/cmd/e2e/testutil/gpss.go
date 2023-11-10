/*
Package testutil is a set of tool fucntions for end to end tests.
All the end to end tests should use the functions here instead of executing a OS command self.
Don't rely on OS command, use the functions here, if there is not, create one.
ex: start a gpss server, submit a job and etc.
*/
package testutil

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/cmd"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/util"
)

const (
	messageBufSize = 1000 // internal use
)

// Config error message
const (
	InvalidConfigReponse = "connection refused"
)

var (
	// GpssProgramForTest is the binary name which used in end to end tests
	GpssProgramForTest = ""
	GpssProgram        = ""
)

func init() {
	gpsssrc, ok := os.LookupEnv("GPSS_SRC_PATH")
	if !ok {
		panic("GPSS_SRC_PATH environment variable not set")
	}
	GpssProgramForTest = path.Join(gpsssrc, "gpss.test")
	GpssProgram = path.Join(gpsssrc, "gpss")
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpssE2e, Dir: "./"})
	gpss.InitGlobalLogger(l)
}

// StartDefaultGpssServer starts a gpss server by context and flagers
// arguments are also in flagers, see Example test
// the function will block until one of theses cases is matched:
// 1. context is done
// 2. an error is returned
// 3. panic when start a command
// never pass a context without timeout or cancel function
// the output will print the command's stdout, stderr and the err returned by the command.Wait()
// if the context is done or there is an error, the response message will put in the output and the output will close
func StartDefaultGpssServer(ctx context.Context, flags Flager) (command *exec.Cmd, output <-chan string, err error) {
	_ = exec.Command("pkill", path.Base(GpssProgramForTest)).Run()
	return StartGpssServerWithPath(ctx, GpssProgramForTest, flags, true)
}

func StartDefaultGpssServerWithoutTest(ctx context.Context, flags Flager) (command *exec.Cmd, output <-chan string, err error) {
	_ = exec.Command("pkill", path.Base(GpssProgram)).Run()
	return StartGpssServerWithPath(ctx, GpssProgram, flags, false)
}

// StartDefaultGpssServerNoOutput likes StartDefaultGpssServer, but the output channel will be consumed automatically.
func StartDefaultGpssServerNoOutput(ctx context.Context, flags Flager) (command *exec.Cmd, err error) {
	return StartGpssServerWithPathNoOutput(ctx, GpssProgramForTest, flags)
}

type key int

var userKey key

type cmdWaitErr struct {
	err error
}

// start a command and return stdout, stderr
func startCommand(ctx context.Context, name string, args ...string) (command *exec.Cmd, stdout io.ReadCloser, stderr io.ReadCloser, err error) {
	command = exec.CommandContext(ctx, name, args...)
	stdout, err = command.StdoutPipe()
	if err != nil {
		err = util.ErrWrap(err, "command get stdout pipe failed")
		return
	}
	stderr, err = command.StderrPipe()
	if err != nil {
		err = util.ErrWrap(err, "command get stderr pipe failed")
		return
	}
	err = command.Start()
	return
}

// StartGpssServerWithPathNoOutput starts a gpss server with path. The output channel is not returned. Instead, it will be consumed automatically.
func StartGpssServerWithPathNoOutput(ctx context.Context, cmdpath string, flags Flager) (gpssCmd *exec.Cmd, err error) {
	var output <-chan string
	gpssCmd, output, err = StartGpssServerWithPath(ctx, cmdpath, flags, true)
	if err != nil {
		return
	}
	go func() {
		for range output {
		}
	}()
	return
}

// StartGpssServerWithPath starts a gpss server with path
func StartGpssServerWithPath(ctx context.Context, cmdpath string, flags Flager, withCoverage bool) (gpssCmd *exec.Cmd, outputChan <-chan string, err error) {
	if withCoverage {
		flags = WithTestCoverprofile(flags, GetCoverageProfile())
	}
	gpssCmd, stdout, stderr, err := startCommand(ctx, cmdpath, flags.Strings()...)
	log.Printf("%s", gpssCmd)
	if err != nil {
		return
	}
	var errWait = &cmdWaitErr{err: nil}
	ctxControl, canl := context.WithCancel(context.WithValue(ctx, userKey, errWait))
	defer canl()
	// combine pipeline
	stdoutPipe := readerToChan(stdout)
	stderrPipe := readerToChan(stderr)
	var output = make(chan string, 2*messageBufSize)
	outputChan = output
	var messageChan = make(chan string, messageBufSize)

	// Wait() if err, canl()
	go func() {
		err1 := gpssCmd.Wait()
		if nil != err1 {
			errWait.err = err1
			canl()
		}
	}()
	// combinedOut to output
	go func() {
		for {
			select {
			case <-ctxControl.Done():
				drainAllTo(output, stdoutPipe, stderrPipe, messageChan)
				return
			case v, ok := <-stdoutPipe:
				if ok {
					output <- v
				}
			case v, ok := <-stderrPipe:
				if ok {
					output <- v
				}
			}
		}
	}()
	// Wait message and server address
	address, err := waitForMessageValue(ctxControl, output, messageChan, cmd.MessageGpssListenAddressPrefix)
	if nil != err {
		putErrAndClose(err, messageChan)
		return
	}
	err = WaitForAddress(ctxControl, address)
	if nil != err {
		putErrAndClose(err, messageChan)
		return
	}

	close(messageChan)
	return
}

// StartGpssServerWithConfig writes the given config into a config file and starts the gpss server.
func StartGpssServerWithConfig(ctx context.Context, config *common.Config, isDefault bool) (gpsscmd *exec.Cmd, output <-chan string, err error) {
	gpssConfig := "/tmp/gpss_config.json"
	WriteGpssConfigFile(config, gpssConfig)
	args := WithConfig(EmptyFlag(), gpssConfig)
	flag := WithGpssArgsPrefix(args)
	if isDefault {
		gpsscmd, output, err = StartDefaultGpssServer(ctx, flag)
	} else {
		gpsscmd, output, err = StartGpssServerWithPath(ctx, GpssProgramForTest, flag, true)
	}
	return
}

// StartGpssServerWithConfigNoOutput likes StartGpssServerWithConfig but the output is consumed automatically.
func StartGpssServerWithConfigNoOutput(ctx context.Context, config *common.Config) (gpsscmd *exec.Cmd, err error) {
	gpssConfig := "/tmp/gpss_config.json"
	WriteGpssConfigFile(config, gpssConfig)
	args := WithConfig(EmptyFlag(), gpssConfig)
	flag := WithGpssArgsPrefix(args)
	gpsscmd, err = StartDefaultGpssServerNoOutput(ctx, flag)
	return
}

// ShutdownGpssAndSaveCoverageProfile sends SIGUSR1 to gpss.test to save
// coverage profile it generates. Wait until the cov file is created.
func ShutdownGpssAndSaveCoverageProfile(gpsscmd *exec.Cmd) {
	_ = gpsscmd.Process.Signal(syscall.SIGUSR1)
	_, _ = gpsscmd.Process.Wait()
}

// ShutdownGpssWithoutTest send SIGKILL to gpss
func ShutdownGpssWithoutTest(gpsscmd *exec.Cmd) {
	_ = gpsscmd.Process.Signal(syscall.SIGKILL)
}

func drainAllTo(target chan<- string, froms ...<-chan string) {
	g := sync.WaitGroup{}
	for _, from := range froms {
		g.Add(1)
		go func(f <-chan string) {
			drain(target, f)
			g.Done()
		}(from)
	}
	g.Wait()
	close(target)
}

func drain(to chan<- string, from <-chan string) {
	for v := range from {
		// If the the to channel is unbuffered, blocking is expected if the receiver is ready.
		if cap(to) == 0 {
			to <- v
		} else {
			// If the the to channel is buffered, blocking is no expected.
			// The test should check why the buffer is not consumed.
			select {
			case to <- v:
			default:
				// Without checking if channel is full, the test may timeout since the gpss will get stuck with any
				// log statement (waiting stdout to have room for new message).
				panic(fmt.Sprintf("The target channel is full. Consider to increase target channel size (%d).", cap(to)))
			}
		}
	}
}

func putErrAndClose(err error, to chan<- string) {
	if nil != err {
		to <- err.Error()
		close(to)
	}
}

func fromContext(ctx context.Context) (*cmdWaitErr, bool) {
	if v := ctx.Value(userKey); v != nil {
		err, ok := v.(*cmdWaitErr)
		return err, ok
	}
	return nil, false
}

// waitForMessageValue wait until the matchMsg is matched by the source reader and return the value of key matchMsg
func waitForMessageValue(ctx context.Context, from <-chan string, to chan<- string, matchMsg string) (value string, err error) {
	for {
		select {
		case <-ctx.Done():
			if v, ok := fromContext(ctx); ok {
				err = v.err
			} else {
				err = ctx.Err()
			}
			return
		case msg, ok1 := <-from:
			if ok1 {
				to <- msg
				if got, ok := fetchMatchValue(msg, cmd.MessageGpssListenAddressPrefix); ok {
					return got, nil
				}
			}
		}
	}
}

// stop when reader close
func readerToChan(source io.Reader) <-chan string {
	var pipe = make(chan string, messageBufSize)
	scanner := bufio.NewScanner(source)
	go func() {
		for scanner.Scan() {
			pipe <- scanner.Text()
		}
		close(pipe)
	}()
	return pipe
}

// WaitForAddress wait for available address
func WaitForAddress(ctx context.Context, address string) (err error) {
	dialer := &net.Dialer{}
	timer := time.NewTimer(time.Second)
	for {
		select {
		case <-ctx.Done():
			gpss.Glogger.Debugf("WaitForAddress context is done: %v", ctx.Err())
			return util.ErrWrapf(ctx.Err(), "last error from dialer: %v", err)
		case <-timer.C:
			conn, err1 := dialer.DialContext(ctx, "tcp", address)
			if nil != conn {
				conn.Close()
			}
			if nil == err1 {
				return nil
			}
			gpss.Glogger.Debugf("WaitForAddress got err: %v", err1)
			timer.Reset(time.Second)
			err = err1
		}
	}
}

// fetchMatchValue fetch the value by key needle
func fetchMatchValue(haystack string, needle string) (value string, ok bool) {
	if index := strings.Index(haystack, needle); index >= 0 {
		value = haystack[index+len(needle):]
	}
	if "" != value {
		ok = true
	}
	return
}

// ForceStopGpssServer stop a running gpss server
func ForceStopGpssServer() error {
	// TODO
	// there is no need to stop gpss server because of context attached
	// fix this when stop remote gpss server
	return nil
}
