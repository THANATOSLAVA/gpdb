package hub

import (
	"os/exec"
	"sync"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

// Common interface for all hub side streaming RPC servers
type streamSender interface {
	Send(*idl.HubReply) error
}

// hubStreamer is implemented by *HubStream and allows hub functions that are
// not themselves streaming RPC handlers to send log messages to the CLI.
// Only StreamLogMsg is required; the full *HubStream satisfies this interface.
type hubStreamer interface {
	StreamLogMsg(msg string, level ...idl.LogLevel)
}

type HubStream struct {
	mu      sync.Mutex
	handler streamSender
}

func NewHubStream(s streamSender) HubStream {
	return HubStream{
		handler: s,
	}
}

func (h *HubStream) GetHandler() streamSender {
	return h.handler
}

// send serializes all hub-to-client stream writes under a mutex.
func (h *HubStream) send(message *idl.HubReply) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.handler.Send(message)
}

// StreamLogMsg streams a log message from hub to the CLI.
// Default log level is set to INFO
func (h *HubStream) StreamLogMsg(msg string, level ...idl.LogLevel) {
	// if log level is not provided, set it to INFO
	if len(level) == 0 {
		level = append(level, idl.LogLevel_INFO)
	}

	logMsg := &idl.LogMessage{
		Message: msg,
		Level:   level[0],
	}

	message := &idl.HubReply{
		Message: &idl.HubReply_LogMsg{
			LogMsg: logMsg,
		},
	}

	err := h.send(message)
	if err != nil {
		gplog.Error("unable to stream message %q: %s", message, err)
	}
}

// StreamStdoutMsg streams a message from hub to CLI
// which is directly written to the stdout
func (h *HubStream) StreamStdoutMsg(msg string) {
	message := &idl.HubReply{
		Message: &idl.HubReply_StdoutMsg{
			StdoutMsg: msg,
		},
	}

	err := h.send(message)
	if err != nil {
		gplog.Error("unable to stream message %q: %s", message, err)
	}
}

// StreamExecCommand runs the given exec.Cmd and streams its
// stdout and stderr from hub to the CLI
func (h *HubStream) StreamExecCommand(cmd *exec.Cmd, gpHome string) error {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}

	gplog.Verbose("Executing command: %s", cmd.String())
	if err := cmd.Start(); err != nil {
		return err
	}

	var mu sync.Mutex
	// stream the stdout continuously
	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := stdout.Read(buf)
			if err != nil {
				break
			}

			output := string(buf[:n])
			mu.Lock()
			h.StreamStdoutMsg(output)
			mu.Unlock()
		}
	}()

	// stream the stderr continuously
	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := stderr.Read(buf)
			if err != nil {
				break
			}

			output := string(buf[:n])
			mu.Lock()
			h.StreamStdoutMsg(output)
			mu.Unlock()
		}
	}()

	if err := cmd.Wait(); err != nil {
		return err
	}

	return nil
}

// StreamProgressMsg is used to stream progress messages from hub to
// the CLI. On the CLI side a progress bar will be displayed on the stdout
// which will be updated with the current value
func (h *HubStream) StreamProgressMsg(label string, current, total int) {
	message := &idl.HubReply{
		Message: &idl.HubReply_ProgressMsg{
			ProgressMsg: &idl.ProgressMessage{
				Label:   label,
				Current: int32(current),
				Total:   int32(total),
			},
		},
	}

	err := h.send(message)
	if err != nil {
		gplog.Error("unable to stream message %q: %s", message, err)
	}
}

// StreamDeleteMirrorsStatus sends the final DeleteMirrorsStatus summary to the CLI.
func (h *HubStream) StreamDeleteMirrorsStatus(status *idl.DeleteMirrorsStatus) {
	message := &idl.HubReply{
		Message: &idl.HubReply_DeleteMirrorsStatus{
			DeleteMirrorsStatus: status,
		},
	}
	if err := h.send(message); err != nil {
		gplog.Error("unable to stream delete mirrors status: %s", err)
	}
}

/*
StreamRunTaskResponse Command Streams the task PID and task status to the client
as and when it is generated
*/
func (h *HubStream) StreamRunTaskResponse(status *idl.TaskStatusResult, response *idl.TaskExecutionStatus) {
	gplog.Debug("Sending stream data status:%+v and status response: %+v", status, response)

	message := &idl.HubReply{
		Message: &idl.HubReply_RunTaskResponseMsg{
			RunTaskResponseMsg: &idl.DispatchInstantTasksReply{
				TaskStatus:    status,
				TaskRetStatus: response,
			},
		},
	}

	err := h.send(message)
	if err != nil {
		gplog.Error("unable to stream message %q: %s", message, err)
	}
}
