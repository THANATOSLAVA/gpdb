package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/remote"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

var (
	platform Platform
)

type GpPlatform struct {
	OS         string
	User       string
	ServiceCmd string // Binary for managing services
	UserArg    string // systemd always needs a "--user" flag passed, launchctl does not
	ServiceExt string // Extension for service files
	StatusArg  string // Argument passed to ServiceCmd to get status of a service
	ServiceDir string // Directory where we create the user level service files
}

func NewPlatform(os string) (Platform, error) {
	user, err := utils.System.CurrentUser()
	if err != nil {
		return nil, fmt.Errorf("failed to get the current user: %w", err)
	}

	switch os {
	case constants.PlatformDarwin:
		return GpPlatform{
			OS:         constants.PlatformDarwin,
			User:       user.Username,
			ServiceCmd: "launchctl",
			UserArg:    "",
			ServiceExt: "plist",
			StatusArg:  "list",
			ServiceDir: filepath.Join(user.HomeDir, "Library", "LaunchAgents"),
		}, nil

	case constants.PlatformLinux:
		return GpPlatform{
			OS:         constants.PlatformLinux,
			User:       user.Username,
			ServiceCmd: "systemctl",
			UserArg:    "--user",
			ServiceExt: "service",
			StatusArg:  "show",
			ServiceDir: filepath.Join(user.HomeDir, ".config", "systemd", "user"),
		}, nil

	default:
		return nil, errors.New("unsupported OS")
	}
}

type Platform interface {
	CreateServiceDir(hostnames []string) error
	GenerateServiceFileContents(process, gpHome, serviceName string) string
	ReloadHubService(servicePath string) error
	ReloadAgentService(hostList []string, servicePath string) error
	CreateAndInstallHubServiceFile(gpHome, serviceName string) error
	CreateAndInstallAgentServiceFile(hostnames []string, gpHome, serviceName string) error
	GetStartHubCommand(serviceName string) *exec.Cmd
	GetStartAgentCommandString(serviceName string) []string
	RemoveHubService(serviceName string) error
	RemoveAgentService(serviceName string, hostnames []string) error
	RemoveHubServiceFile(serviceName string) error
	RemoveAgentServiceFile(serviceName string, hostnames []string) error
	GetServiceStatusMessage(serviceName string) (string, error)
	ParseServiceStatusMessage(message string) idl.ServiceStatus
	EnableUserLingering(hostnames []string) error
	DisableHubService(serviceName string) error
	DisableAgentService(serviceName string) error
	IsHubServiceActive(serviceName string) bool
}

func GetPlatform() Platform {
	var err error

	if platform == nil {
		platform, err = NewPlatform(runtime.GOOS)
		if err != nil {
			fmt.Printf("error: %s\n", err)
			os.Exit(1)
		}
	}

	return platform
}

func (p GpPlatform) CreateServiceDir(hostnames []string) error {
	_, err := remote.ExecuteRemoteCmd(hostnames, fmt.Sprintf("mkdir -p %s", p.ServiceDir))
	if err != nil {
		return fmt.Errorf("could not create service directory %s on hosts: %w", p.ServiceDir, err)
	}

	gplog.Verbose("Created service file directory %s on all hosts", p.ServiceDir)
	return nil
}

func WriteServiceFile(filename string, contents string) error {
	handle, err := utils.System.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("could not create service file %s: %w", filename, err)
	}
	defer func() { _ = handle.Close() }()

	_, err = handle.WriteString(contents)
	if err != nil {
		return fmt.Errorf("could not write to service file %s: %w", filename, err)
	}

	return nil
}

func (p GpPlatform) GenerateServiceFileContents(process, gpHome, serviceName string) string {
	if p.OS == constants.PlatformDarwin {
		return GenerateDarwinServiceFileContents(process, gpHome, serviceName)
	}

	return GenerateLinuxServiceFileContents(process, gpHome, serviceName)
}

func GenerateDarwinServiceFileContents(process, gpHome, serviceName string) string {
	template := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>%[3]s_%[1]s</string>
    <key>ProgramArguments</key>
    <array>
        <string>%[2]s/bin/gpservice</string>
        <string>%[1]s</string>
    </array>
	<key>EnvironmentVariables</key>
	<dict>
	    <key>PATH</key>
		<string>%[4]s</string>
	</dict>
</dict>
</plist>
`
	return fmt.Sprintf(template, process, gpHome, serviceName, os.Getenv("PATH"))
}

func GenerateLinuxServiceFileContents(process, gpHome, serviceName string) string {
	template := `[Unit]
Description=Greenplum Database management utility %[1]s

[Service]
Type=simple
Environment=GPHOME=%[2]s
ExecStart=%[2]s/bin/gpservice %[1]s
Restart=on-failure
KillMode=process

[Install]
WantedBy=default.target
`
	return fmt.Sprintf(template, process, gpHome, serviceName)
}

func (p GpPlatform) CreateAndInstallHubServiceFile(gpHome, serviceName string) error {
	hubServiceContents := p.GenerateServiceFileContents("hub", gpHome, serviceName)
	hubServiceFilePath := filepath.Join(p.ServiceDir, fmt.Sprintf("%s_hub.%s", serviceName, p.ServiceExt))
	err := WriteServiceFile(hubServiceFilePath, hubServiceContents)
	if err != nil {
		return err
	}

	err = p.ReloadHubService(hubServiceFilePath)
	if err != nil {
		return err
	}

	gplog.Verbose("Wrote hub service file to %s on coordinator host", hubServiceFilePath)
	return nil
}

func (p GpPlatform) ReloadHubService(servicePath string) error {
	if p.OS == constants.PlatformDarwin {
		// launchctl does not have a single reload command. Hence unload and load the file to update the configuration.
		out, err := utils.System.ExecCommand(p.ServiceCmd, "unload", servicePath).CombinedOutput()
		if err != nil {
			return fmt.Errorf("could not unload hub service file %s: %s, %w", servicePath, out, err)
		}

		out, err = utils.System.ExecCommand(p.ServiceCmd, "load", servicePath).CombinedOutput()
		if err != nil {
			return fmt.Errorf("could not load hub service file %s: %s, %w", servicePath, out, err)
		}

		return nil
	}

	out, err := utils.System.ExecCommand(p.ServiceCmd, p.UserArg, "daemon-reload").CombinedOutput()
	if err != nil {
		return fmt.Errorf("could not reload hub service file %s: %s, %w", servicePath, out, err)
	}

	return nil
}

func (p GpPlatform) ReloadAgentService(hostnames []string, servicePath string) error {
	if p.OS == constants.PlatformDarwin {
		// launchctl does not have a single reload command. Hence unload and load the file to update the configuration.
		_, err := remote.ExecuteRemoteCmd(hostnames, fmt.Sprintf("%s unload %s", p.ServiceCmd, servicePath))
		if err != nil {
			return fmt.Errorf("could not unload agent service file %s on segment hosts: %w", servicePath, err)
		}

		_, err = remote.ExecuteRemoteCmd(hostnames, fmt.Sprintf("%s load %s", p.ServiceCmd, servicePath))
		if err != nil {
			return fmt.Errorf("could not load agent service file %s on segment hosts: %w", servicePath, err)
		}

		return nil
	}

	_, err := remote.ExecuteRemoteCmd(hostnames, fmt.Sprintf("%s %s daemon-reload", p.ServiceCmd, p.UserArg))
	if err != nil {
		return fmt.Errorf("could not reload agent service file %s on segment hosts: %w", servicePath, err)
	}
	return nil
}

func (p GpPlatform) CreateAndInstallAgentServiceFile(hostnames []string, gpHome, serviceName string) error {
	agentServiceContents := p.GenerateServiceFileContents("agent", gpHome, serviceName)
	localAgentServiceFilePath := filepath.Join(os.TempDir(), fmt.Sprintf("%s_agent.%s", serviceName, p.ServiceExt))
	err := WriteServiceFile(localAgentServiceFilePath, agentServiceContents)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(localAgentServiceFilePath) }()

	remoteAgentServiceFilePath := filepath.Join(p.ServiceDir, fmt.Sprintf("%s_agent.%s", serviceName, p.ServiceExt))
	err = remote.ExecuteRemoteCopy(hostnames, localAgentServiceFilePath, remoteAgentServiceFilePath)
	if err != nil {
		return fmt.Errorf("could not copy agent service file to segment hosts: %w", err)
	}

	err = p.ReloadAgentService(hostnames, remoteAgentServiceFilePath)
	if err != nil {
		return err
	}

	gplog.Verbose("Wrote agent service file to %s on segment hosts", remoteAgentServiceFilePath)
	return nil
}

func (p GpPlatform) GetStartHubCommand(serviceName string) *exec.Cmd {

	var args []string
	if p.OS == constants.PlatformDarwin {
		args = []string{"start", fmt.Sprintf("%s_hub", serviceName)}
	} else {
		args = []string{p.UserArg, "--now", "enable", fmt.Sprintf("%s_hub", serviceName)}
	}
	return utils.System.ExecCommand(p.ServiceCmd, args...)
}

func (p GpPlatform) GetStartAgentCommandString(serviceName string) []string {
	if p.OS == constants.PlatformDarwin {
		return []string{p.ServiceCmd, "start", fmt.Sprintf("%s_agent", serviceName)}
	}
	return []string{p.ServiceCmd, p.UserArg, "--now", "enable", fmt.Sprintf("%s_agent", serviceName)}

}

/*  This function removes the systemctl Hub Service. This function handles the removal from Mac and Linux
*   The correct flow to delete a systemctl service on linux is as follows
*
*    Linux
*    1. Stop and Disable the services  (This step is called by gpservice delete cli )
*	 2. Remove the service files
*	 3. Reload systemctl.
*
*    In MacOS/Darwin, there is no systemctl
*    1. Stop and Disable the services  (This step is called by gpservice delete cli )
*	 2. Remove the service files
*	 3. Remove launchctl service.
*
 */
func (p GpPlatform) RemoveHubService(serviceName string) error {

	err := p.RemoveHubServiceFile(serviceName)
	if err != nil {
		return err
	}

	if p.OS == constants.PlatformDarwin {
		out, err := utils.System.ExecCommand(p.ServiceCmd, "remove", fmt.Sprintf("%s_hub", serviceName)).CombinedOutput()
		if err != nil {
			return fmt.Errorf("could not remove hub service %s: %s", fmt.Sprintf("%s_hub", serviceName), out)
		}
		return nil
	}

	hubServiceFilePath := filepath.Join(p.ServiceDir, fmt.Sprintf("%s_hub.%s", serviceName, p.ServiceExt))
	err = p.ReloadHubService(hubServiceFilePath)
	if err != nil {
		return err
	}
	return nil
}

/*  This function removes the systemctl Agent Service. This function handles the removal from Mac and Linux
*   The correct flow to delete a systemctl service on linux is as follows
*
*    1. Stop and Disable the services  (This step is called by gpservice delete cli )
*	 2. Remove the service files
*	 3. Reload systemctl.
*
*    In MacOS/Darwin, there is no systemctl
*    1. Stop and Disable the services  (This step is called by gpservice delete cli )
*	 2. Remove the service files
*	 3. Remove launchctl service.
*
 */
func (p GpPlatform) RemoveAgentService(serviceName string, hostnames []string) error {

	err := p.RemoveAgentServiceFile(serviceName, hostnames)
	if err != nil {
		return err
	}

	if p.OS == constants.PlatformDarwin {
		_, err := remote.ExecuteRemoteCmd(hostnames, fmt.Sprintf("%s remove %s_agent", p.ServiceCmd, serviceName))
		if err != nil {
			return fmt.Errorf("could not remove agent service %s on segment hosts: %w", fmt.Sprintf("%s_agent", serviceName), err)
		}
		return nil
	}

	remoteAgentServiceFilePath := fmt.Sprintf("%s/%s_agent.%s", p.ServiceDir, serviceName, p.ServiceExt)
	err = p.ReloadAgentService(hostnames, remoteAgentServiceFilePath)
	if err != nil {
		return err
	}
	return nil
}

func (p GpPlatform) RemoveHubServiceFile(serviceName string) error {
	hubServiceFilePath := filepath.Join(p.ServiceDir, fmt.Sprintf("%s_hub.%s", serviceName, p.ServiceExt))

	err := utils.System.Remove(hubServiceFilePath)
	if err != nil {
		if os.IsNotExist(err) {
			gplog.Warn("%s\nTo avoid unexpected behaviour try manually removing the hub service file if exists", err)
			return nil
		}
		return fmt.Errorf("could not remove hub service file %s: %w. Try running 'gpservice delete again", hubServiceFilePath, err)
	}

	gplog.Verbose("Successfully removed hub service file %s from coordinator host", hubServiceFilePath)
	return nil
}

func (p GpPlatform) RemoveAgentServiceFile(serviceName string, hostnames []string) error {
	remoteAgentServiceFilePath := filepath.Join(p.ServiceDir, fmt.Sprintf("%s_agent.%s", serviceName, p.ServiceExt))
	_, err := remote.ExecuteRemoteCmd(hostnames, fmt.Sprintf("rm %s", remoteAgentServiceFilePath))
	if err != nil {
		//Checking the error String as we are getting error not able to execute
		if strings.Contains(err.Error(), "No such file or directory") {
			gplog.Warn("%s\nTo avoid unexpected behaviour try manually removing the agent service file if exists", err)
			return nil
		}
		return fmt.Errorf("could not remove agent service file %s on hosts: %w", remoteAgentServiceFilePath, err)
	}

	gplog.Verbose("Successfully removed agent service file %s from segment hosts", remoteAgentServiceFilePath)
	return nil
}

func (p GpPlatform) GetServiceStatusMessage(serviceName string) (string, error) {
	args := []string{p.UserArg, p.StatusArg, serviceName}

	if p.OS == constants.PlatformDarwin { // empty strings are also treated as arguments
		args = args[1:]
	}

	output, err := utils.System.ExecCommand(p.ServiceCmd, args...).CombinedOutput()
	if err != nil {
		if err.Error() != "exit status 3" { // 3 = service is stopped
			return "", fmt.Errorf("failed to get service status: %s, %w", output, err)
		}
	}

	return string(output), nil
}

/*
Example service status output

Linux:
ExecMainStartTimestamp=Sun 2023-08-20 14:43:35 UTC
ExecMainPID=83008
ExecMainCode=0
ExecMainStatus=0

Darwin:

	{
		"PID" = 19909;
		"Program" = "/usr/local/gpdb/bin/gpservice";
		"ProgramArguments" = (
			"/usr/local/gpdb/bin/gpservice";
			"hub";
		);
	};
*/
func (p GpPlatform) ParseServiceStatusMessage(message string) idl.ServiceStatus {
	var uptime string
	var pid int

	lines := strings.Split(message, "\n")
	for _, line := range lines {
		line = strings.TrimSuffix(strings.TrimSpace(line), ";")
		switch {
		case strings.HasPrefix(line, "\"PID\" ="): // for darwin
			results := strings.Split(line, " = ")
			pid, _ = strconv.Atoi(results[1])

		case strings.HasPrefix(line, "MainPID="): // for linux
			results := strings.Split(line, "=")
			pid, _ = strconv.Atoi(results[1])

		case strings.HasPrefix(line, "ActiveEnterTimestamp="): // for linux
			result := strings.Split(line, "=")
			uptime = result[1]
		}
	}

	status := "not running"
	if pid > 0 {
		status = "running"
	}

	return idl.ServiceStatus{Status: status, Uptime: uptime, Pid: uint32(pid)}
}

// Allow systemd services to run on startup and be started/stopped without root access
// This is a no-op on Mac, as launchctl lacks the concept of user lingering
func (p GpPlatform) EnableUserLingering(hostnames []string) error {
	if p.OS != "linux" {
		return nil
	}

	_, err := remote.ExecuteRemoteCmd(hostnames, fmt.Sprintf("loginctl enable-linger %s", p.User))
	if err != nil {
		return fmt.Errorf("could not enable user lingering: %w", err)
	}

	return nil
}

/* This function calls systemctl disable. This just disables the service,
* meaning the service will not be restarted upon reboot. It does not stop
* the service. In case of Mac-OS its a no-op.
 */
func (p GpPlatform) DisableHubService(serviceName string) error {

	if p.OS == constants.PlatformLinux {
		out, err := utils.System.ExecCommand(p.ServiceCmd, p.UserArg, "disable", fmt.Sprintf("%s_hub", serviceName)).CombinedOutput()
		if err != nil {
			return fmt.Errorf("could not disable hub service %s: %s", fmt.Sprintf("%s_hub", serviceName), out)
		}
	}
	return nil
}

/* This function calls systemctl disable. This just disables the service,
* meaning the service will not be restarted upon reboot. It does not stop
* the service. In case of Mac-OS its a no-op.
 */
func (p GpPlatform) DisableAgentService(serviceName string) error {

	if p.OS == constants.PlatformLinux {

		out, err := utils.System.ExecCommand(p.ServiceCmd, p.UserArg, "disable", fmt.Sprintf("%s_agent", serviceName)).CombinedOutput()
		if err != nil {
			return fmt.Errorf("could not disable agent service %s: %s", fmt.Sprintf("%s_agent", serviceName), out)
		}
	}
	return nil
}

func (p GpPlatform) IsHubServiceActive(serviceName string) bool {
	if p.OS == constants.PlatformDarwin {
		return false
	}

	cmd := utils.System.ExecCommand(p.ServiceCmd, p.UserArg, "is-active", fmt.Sprintf("%s_hub", serviceName))
	utils.LogExecCmd(cmd)

	// We ignore the the error since this command will return a non-zero
	// exit code if the service is inactive. So we only rely on command output.
	output, _ := cmd.CombinedOutput()
	state := strings.TrimSpace(string(output))

	return state == "active"
}
