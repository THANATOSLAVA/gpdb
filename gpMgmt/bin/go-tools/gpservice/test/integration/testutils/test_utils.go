package testutils

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/internal/platform"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
)

type Command struct {
	host   string
	cmdStr string
	args   []string
}

type CmdResult struct {
	OutputMsg string
	ExitCode  int
}

const ExitCode1 = 1

func ConfigureAndStartServices(hostfile string) error {
	result, err := RunGPServiceInit(true, "--hostfile", hostfile)
	if err != nil {
		return fmt.Errorf("failed to configure the services: %v, %v", result.OutputMsg, err)
	}

	result, err = RunGpserviceStart()
	if err != nil {
		return fmt.Errorf("failed to start the services: %v, %v", result.OutputMsg, err)
	}

	startTime := time.Now()
	timeout := 10 * time.Second

	for {
		result, err := RunGpserviceStatus()
		if err == nil {
			return nil
		}

		if time.Since(startTime) >= timeout {
			return fmt.Errorf("failed to configure services after %v seconds: %v, %v", timeout, result.OutputMsg, err)
		}

		time.Sleep(500 * time.Millisecond)
	}
}

func RunGPServiceInit(useCert bool, params ...string) (CmdResult, error) {
	var args []string

	if useCert {
		args = append([]string{"init"}, CertificateParams...)
		args = append(args, params...)
	} else {
		args = append([]string{"init"}, params...)
	}

	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   args,
	}
	return runCmd(genCmd)
}

func RunGpserviceStart(params ...string) (CmdResult, error) {
	params = append([]string{"start"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmd(genCmd)
}

func RunGpserviceStop(params ...string) (CmdResult, error) {
	params = append([]string{"stop"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmd(genCmd)
}

func RunGpserviceStatus(params ...string) (CmdResult, error) {
	params = append([]string{"status"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmd(genCmd)
}

func RunGpServiceDelete(params ...string) (CmdResult, error) {
	params = append([]string{"delete"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmd(genCmd)
}

func RunInitCluster(params ...string) (CmdResult, error) {
	params = append([]string{"init"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultGpCtlName,
		args:   params,
	}
	return runCmd(genCmd)
}

// RunDeleteMirrors runs "gpctl delete mirrors <params...>".
// For non-destructive invocations pass --dry-run or --clean.
func RunDeleteMirrors(params ...string) (CmdResult, error) {
	params = append([]string{"delete", "mirrors"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultGpCtlName,
		args:   params,
	}
	return runCmd(genCmd)
}

// RunDeleteMirrorsWithConfirm runs "gpctl delete mirrors <params...>" and
// automatically confirms the destructive-action prompt by writing "y" to stdin.
func RunDeleteMirrorsWithConfirm(params ...string) (CmdResult, error) {
	params = append([]string{"delete", "mirrors"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultGpCtlName,
		args:   params,
	}
	return runCmdWithUserInput(genCmd, "y")
}

// RunDeleteMirrorsCleanWithConfirm runs "gpctl delete mirrors --clean" and
// automatically confirms the pre-catalog rollback prompt by writing "y" to stdin.
// Use this helper for tests that inject a pre-catalog state file (catalog_updated=false).
func RunDeleteMirrorsCleanWithConfirm(params ...string) (CmdResult, error) {
	params = append([]string{"delete", "mirrors", "--clean"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultGpCtlName,
		args:   params,
	}
	return runCmdWithUserInput(genCmd, "y")
}

func RunGpConfig(params ...string) (CmdResult, error) {
	allParams := append([]string{"gpconfig"}, params...)

	genCmd := Command{
		cmdStr: allParams[0],
		args:   allParams[1:],
	}

	return runCmd(genCmd)
}

func DisableAndDeleteHubServiceFile(t *testing.T, p platform.Platform, serviceName string) {
	serviceDir, serviceExt, serviceCmd := GetServiceDetails(p)
	hubServiceFile := filepath.Join(serviceDir, fmt.Sprintf("%s.%s", serviceName, serviceExt))
	fmt.Print(hubServiceFile)
	result, err := UnloadSvcFile(serviceCmd, hubServiceFile)
	if err != nil {
		t.Errorf("failed to unload hub service file. error: %v ,out: %v", err, result.OutputMsg)
	}
	err = os.RemoveAll(hubServiceFile)
	if err != nil {
		t.Errorf("failed to remove hub service file, error: %v ,out: %v", err, result.OutputMsg)
	}
}

func DisableAndDeleteAgentServiceFile(t *testing.T, p platform.Platform, serviceName string) {
	serviceDir, serviceExt, serviceCmd := GetServiceDetails(p)
	agentServiceFile := filepath.Join(serviceDir, fmt.Sprintf("%s.%s", serviceName, serviceExt))
	fmt.Print(agentServiceFile)
	result, err := UnloadSvcFile(serviceCmd, agentServiceFile)
	if err != nil {
		t.Errorf("failed to unload agent service file. error: %v ,out: %v", err, result.OutputMsg)
	}
	err = os.RemoveAll(agentServiceFile)
	if err != nil {
		t.Errorf("failed to remove agent service file. error: %v ,out: %v", err, result.OutputMsg)
	}
}

func RunGpStatus(params ...string) (CmdResult, error) {
	allParams := append([]string{"gpstate"}, params...)

	genCmd := Command{
		cmdStr: allParams[0],
		args:   allParams[1:],
	}

	return runCmd(genCmd)
}

func RunGpCheckCat(params ...string) (CmdResult, error) {
	allParams := append([]string{"gpcheckcat"}, params...)

	genCmd := Command{
		cmdStr: allParams[0],
		args:   allParams[1:],
	}

	return runCmd(genCmd)
}

func RunGpStop(params ...string) (CmdResult, error) {
	allParams := append([]string{"gpstop", "-a"}, params...)

	genCmd := Command{
		cmdStr: allParams[0],
		args:   allParams[1:],
	}

	return runCmd(genCmd)
}

func RunGpRecoverSeg(params ...string) (CmdResult, error) {
	allParams := append([]string{"gprecoverseg", "-a"}, params...)

	genCmd := Command{
		cmdStr: allParams[0],
		args:   allParams[1:],
	}

	return runCmd(genCmd)
}

// RunGpAddMirrors runs "gpaddmirrors -a <params...>" to add or restore mirrors
// on an existing GPDB6 cluster. It is used by the gpctl delete mirrors
// integration tests to restore mirrors after a destructive delete operation.
func RunGpAddMirrors(params ...string) (CmdResult, error) {
	allParams := append([]string{"gpaddmirrors", "-a"}, params...)

	genCmd := Command{
		cmdStr: allParams[0],
		args:   allParams[1:],
	}

	return runCmd(genCmd)
}

func RunGpStopSegment(dataDir, hostname string) error {
	cmdStr := fmt.Sprintf("source %s/greenplum_path.sh && pg_ctl stop -m fast -D %s -w -t 120", os.Getenv("GPHOME"), dataDir)
	cmd := exec.Command("ssh", hostname, cmdStr)

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("failed to stop segment via SSH: %v", err)
	}
	return nil
}

func RunGpStart(params ...string) (CmdResult, error) {
	allParams := append([]string{"gpstart", "-a"}, params...)

	genCmd := Command{
		cmdStr: allParams[0],
		args:   allParams[1:],
	}

	return runCmd(genCmd)
}

func DeleteCluster() (CmdResult, error) {
	genCmd := Command{
		cmdStr: "bash",
		args:   []string{"-c", "echo -e 'y\ny' | gpdeletesystem"},
	}
	return runCmd(genCmd)
}

func ParseConfig(t *testing.T, configFile string) gpservice_config.Config {
	gpConfig := gpservice_config.Config{}
	gpConfig.Credentials = &utils.GpCredentials{}
	config, err := os.Open(configFile)
	if err != nil {
		t.Errorf("failed to open config file, error: %v", err)
	}
	defer func() { _ = config.Close() }()
	byteValue, err := io.ReadAll(config)
	if err != nil {
		t.Errorf("failed to read config file, error: %v", err)
	}

	err = json.Unmarshal(byteValue, &gpConfig)
	if err != nil {
		t.Errorf("failed to marshal config file, error: %v", err)
	}
	return gpConfig
}

func CleanupFilesOnHub(files ...string) error {
	for _, f := range files {
		err := os.RemoveAll(f)
		if err != nil {
			return err
		}
	}
	return nil
}

func CleanupFilesOnAgents(file string, hosts []string) {
	cmdStr := fmt.Sprintf("/bin/bash -c 'rm -rf %s && echo $?'", file)
	for _, host := range hosts {
		cmd := exec.Command("ssh", host, cmdStr)
		_, _ = cmd.CombinedOutput()
	}
}

func CpCfgWithoutCertificates(t *testing.T, name string) {
	cfg := ParseConfig(t, DefaultConfigurationFile)

	cfg.Credentials = &utils.GpCredentials{
		TlsEnabled: true,
	}
	content, err := json.Marshal(cfg)
	if err != nil {
		t.Errorf("failed to marshal config file, error: %v", err)
	}

	err = os.MkdirAll(filepath.Dir(name), 0755)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err = os.WriteFile(name, content, 0777)
	if err != nil {
		t.Errorf("failed to write config file, error: %v", err)
	}
}

func extractPID(outMessage string) string {
	pidRegex1 := regexp.MustCompile(`"PID"\s*=\s*(\d+);`)
	pidRegex2 := regexp.MustCompile(`MainPID=(\d+)`)
	pidRegex3 := regexp.MustCompile(`\b(\d+)\s+\w+\b`)
	if match := pidRegex1.FindStringSubmatch(outMessage); len(match) >= 2 {
		return match[1]
	} else if match = pidRegex2.FindStringSubmatch(outMessage); len(match) >= 2 {
		return match[1]
	}

	for _, line := range strings.Split(outMessage, "\n") {
		if strings.Contains(line, "(LISTEN)") && pidRegex3.MatchString(line) {
			match := pidRegex3.FindStringSubmatch(line)
			if len(match) > 1 {
				return match[1]
			}
		}
	}

	return "0"
}

func runCmd(cmd Command) (CmdResult, error) {
	var cmdObj *exec.Cmd
	if cmd.host == "" || cmd.host == DefaultHost {
		cmdObj = exec.Command(cmd.cmdStr, cmd.args...)
	} else {
		subCmd := exec.Command(cmd.cmdStr, cmd.args...)
		cmdObj = exec.Command("ssh", cmd.host, subCmd.String())
	}

	out, err := cmdObj.CombinedOutput()
	result := CmdResult{
		OutputMsg: string(out),
		ExitCode:  cmdObj.ProcessState.ExitCode(),
	}

	return result, err
}

func runCmdWithUserInput(cmd Command, userinput string) (CmdResult, error) {
	var cmdObj *exec.Cmd
	if cmd.host == "" || cmd.host == DefaultHost {
		cmdObj = exec.Command(cmd.cmdStr, cmd.args...)
	} else {
		subCmd := exec.Command(cmd.cmdStr, cmd.args...)
		cmdObj = exec.Command("ssh", cmd.host, subCmd.String())
	}

	stdin, _ := cmdObj.StdinPipe()
	go func() {
		defer func() { _ = stdin.Close() }()
		_, err := io.WriteString(stdin, userinput+"\n")
		if err != nil {
			return
		}
	}()

	out, err := cmdObj.CombinedOutput()
	result := CmdResult{
		OutputMsg: string(out),
		ExitCode:  cmdObj.ProcessState.ExitCode(),
	}

	return result, err
}

func RunInitClusterwithUserInput(userinput string, params ...string) (CmdResult, error) {
	params = append([]string{"init"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultGpCtlName,
		args:   params,
	}
	return runCmdWithUserInput(genCmd, userinput)
}

func GetServiceDetails(p platform.Platform) (string, string, string) {
	serviceDir := p.(platform.GpPlatform).ServiceDir
	serviceExt := p.(platform.GpPlatform).ServiceExt
	serviceCmd := p.(platform.GpPlatform).ServiceCmd

	return serviceDir, serviceExt, serviceCmd
}

func UnloadSvcFile(cmd string, file string) (CmdResult, error) {
	genCmd := Command{
		cmdStr: cmd,
	}
	if cmd == "launchctl" {
		genCmd.args = []string{"unload", file}

	} else {
		genCmd.args = []string{"--user", "stop", file}
	}
	return runCmd(genCmd)

}

func DeleteServiceFiles(p platform.Platform) error {
	serviceDir, serviceExt, _ := GetServiceDetails(p)
	filesToUnload := GetSvcFiles(serviceDir, serviceExt)
	for _, filePath := range filesToUnload {
		err := os.RemoveAll(filePath)
		if err != nil {
			return err
		}
	}
	return nil
}

func DisableAndDeleteServiceFiles(p platform.Platform) error {
	serviceDir, serviceExt, serviceCmd := GetServiceDetails(p)
	filesToUnload := GetSvcFiles(serviceDir, serviceExt)
	for _, filePath := range filesToUnload {
		fullPath := filepath.Join(serviceDir, filepath.Base(filePath))
		_, err := UnloadSvcFile(serviceCmd, fullPath)
		if err != nil {
			return err
		}
		err = os.RemoveAll(filePath)
		if err != nil {
			return err
		}
	}
	return nil
}

func GetSvcFiles(svcDir string, svcExtention string) []string {
	pattern := filepath.Join(svcDir, fmt.Sprintf("*.%s", svcExtention))
	fileList, _ := filepath.Glob(pattern)
	return fileList
}

func InitService(t *testing.T, hostfile string, usecert bool, params []string) {
	result, err := RunGPServiceInit(usecert, append(
		[]string{
			"--hostfile", hostfile,
		},
		params...)...)

	if err != nil {
		t.Errorf("\nUnexpected error: %v out:%v", err, result)
	}
}

func CopyFile(t *testing.T, src, dest string) {
	input, err := os.ReadFile(src)
	if err != nil {
		t.Errorf("failed while reading file. error: %v", err)
	}

	err = os.WriteFile(dest, input, 0644)
	if err != nil {
		t.Errorf("failed while writing file. error: %v", err)
	}
}

func GetSvcStatusOnHost(p platform.GpPlatform, serviceName string, host string) (CmdResult, error) {
	args := []string{p.UserArg, p.StatusArg, serviceName}

	if p.OS == "darwin" {
		args = args[1:]
	}
	genCmd := Command{
		cmdStr: p.ServiceCmd,
		args:   args,
	}
	genCmd.host = host

	return runCmd(genCmd)
}

func GetListeningProcess(port int, host string) string {
	var output string
	if host == DefaultHost || host == "" {
		cmd := exec.Command("lsof", fmt.Sprintf("-i:%d", port))
		out, _ := cmd.CombinedOutput()
		output = string(out)
	} else {
		genCmd := Command{
			cmdStr: fmt.Sprintf("lsof -i:%d", port),
			host:   host,
		}
		result, _ := runCmd(genCmd)
		output = result.OutputMsg
	}

	return extractPID(output)
}

func ExtractStatusData(data string) map[string]map[string]string {
	lines := strings.Split(data, "\n")
	dataMap := make(map[string]map[string]string)

	for i := 1; i < len(lines); i++ {
		fields := strings.Fields(lines[i])
		if len(fields) >= 4 {
			role := fields[0] // agent or hub
			host := fields[1]
			pid := fields[3]

			// Create a map for the role if it doesn't exist
			if _, ok := dataMap[role]; !ok {
				dataMap[role] = make(map[string]string)
			}

			// Add host and pid to the role's map
			dataMap[role][host] = pid
		}
	}

	return dataMap
}

func GetHostListFromFile(hostfile string) []string {
	content, _ := os.ReadFile(hostfile)
	return strings.Fields(string(content))
}

func GetTempFile(t *testing.T, name string) string {
	dir := t.TempDir()
	return filepath.Join(dir, name)
}

func CheckifClusterisRunning(hostlist []string) (CmdResult, error) {

	var result CmdResult
	var err error
	cmdStr := "/bin/bash -c 'ps -ef | grep postgres | wc -l'"

	for _, hostname := range hostlist {
		genCmd := Command{
			cmdStr: cmdStr,
			host:   hostname,
		}
		result, err := runCmd(genCmd)

		if err == nil && strings.TrimSpace(result.OutputMsg) != "2" {
			return result, err
		}

	}

	return result, err
}

func CheckifdataDirIsEmpty(hostmap map[string][]string) (CmdResult, error) {

	var result CmdResult
	var err error
	for hostname, datadirs := range hostmap {
		for _, dir := range datadirs {
			cmdStr := fmt.Sprintf("/bin/bash -c 'ls -l %s | wc -l'", dir)
			genCmd := Command{
				cmdStr: cmdStr,
				host:   hostname,
			}
			result, err = runCmd(genCmd)
			if err == nil && strings.TrimSpace(result.OutputMsg) != "1" {
				return result, err
			}
		}
	}
	return result, err
}

func CheckServiceFilesNotExist(t *testing.T, hosts []string) {
	t.Helper()
	var (
		defaultServiceDir string
		serviceExt        string
	)
	p := platform.GetPlatform()
	defaultServiceDir, serviceExt, _ = GetServiceDetails(p)

	agentFile := fmt.Sprintf("%s/%s_%s.%s", defaultServiceDir, constants.DefaultServiceName, "agent", serviceExt)
	hubFile := fmt.Sprintf("%s/%s_%s.%s", defaultServiceDir, constants.DefaultServiceName, "hub", serviceExt)

	//check if file exists on agents
	cmdStr := fmt.Sprintf("/bin/bash -c 'test -e %s && echo $?'", agentFile)
	for _, host := range hosts {
		cmd := exec.Command("ssh", host, cmdStr)
		out, _ := cmd.CombinedOutput()
		if strings.TrimSpace(string(out)) == "0" {
			t.Errorf("File %s found on %s", agentFile, host)
		}
	}
	//check if services files exists on hub
	if _, err := os.Stat(hubFile); err == nil {
		t.Errorf("File %s found", hubFile)
	}

}

func CheckServiceNotRunning(t *testing.T, hosts []string) {
	t.Helper()
	p := platform.GetPlatform()

	for _, svc := range []string{"gpservice_hub", "gpservice_agent"} {
		hostList := hosts[:1]
		if svc == "gpservice_agent" {
			hostList = hosts
		}
		for _, host := range hostList {
			status, _ := GetSvcStatusOnHost(p.(platform.GpPlatform), svc, host)
			VerifySvcNotRunning(t, status.OutputMsg)
		}
	}
}

// test setup with cleanup
func TestSetupInitService(t *testing.T, hostfile string, usecert bool, param []string) {
	InitService(t, hostfile, usecert, param)

	t.Cleanup(func() {
		result, err := RunGpServiceDelete()
		if err != nil {
			t.Errorf("Error deleting gpservice hosts: %vm Out:%v", err, result)
		}

	})

}

func TestSetupInitAndStartService(t *testing.T, hostfile string) {
	err := ConfigureAndStartServices(hostfile)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		result, err := RunGpServiceDelete()
		if err != nil {
			t.Errorf("Error deleting gpservice hosts: %vm Out:%v", err, result)
		}

		homeDir, _ := os.UserHomeDir()
		_ = os.RemoveAll(filepath.Join(homeDir, fmt.Sprintf("greenplum-%d", constants.GPDBMajorVersion)))
	})

}

func RuntaskSchedule(userinput string, params ...string) (CmdResult, error) {
	params = append([]string{"task", "schedule"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmdWithUserInput(genCmd, userinput)
}
func RuntaskShowEnv() (CmdResult, error) {
	params := []string{"task", "environment"}
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmdWithUserInput(genCmd, "")
}

func RuntaskPause(params ...string) (CmdResult, error) {
	params = append([]string{"task", "pause"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmd(genCmd)
}

func RuntaskPauseWithUserInput(userinput string, params ...string) (CmdResult, error) {
	params = append([]string{"task", "pause"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmdWithUserInput(genCmd, userinput)
}

func RuntaskResume(params ...string) (CmdResult, error) {
	params = append([]string{"task", "resume"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmd(genCmd)
}

func RuntaskStatus(params ...string) (CmdResult, error) {
	params = append([]string{"task", "status"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmd(genCmd)
}

func RuntaskExport() (CmdResult, error) {
	params := []string{"task", "export"}
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmd(genCmd)
}

func RuntaskExecute(params ...string) (CmdResult, error) {
	params = append([]string{"task", "execute"}, params...)
	genCmd := Command{
		cmdStr: constants.DefaultUtilityName,
		args:   params,
	}
	return runCmd(genCmd)
}

func getSpaceAlignedHeaderLengths(headerLine string) map[string]int {
	headerLengths := make(map[string]int)
	header := ""
	length := 0

	for i, char := range headerLine {
		length++
		if char != ' ' {
			header += string(char)
		} else {
			if len(header) > 0 && (i == len(headerLine)-1 || headerLine[i+1] != ' ') {
				headerLengths[strings.TrimSpace(header)] = length
				header = ""
				length = 0
			}
		}
	}

	if len(header) > 0 {
		headerLengths[strings.TrimSpace(header)] = length
	}

	return headerLengths
}

func splitValueCharWise(line string, headers []string, headerLengths map[string]int) map[string]string {
	fields := make(map[string]string)
	pos := 0

	for _, header := range headers {
		length := headerLengths[header]
		if pos+length > len(line) {
			fields[header] = strings.TrimSpace(line[pos:])
		} else {
			fields[header] = strings.TrimSpace(line[pos : pos+length])
		}
		pos += length
	}

	return fields
}

func parseTable(data string) map[string][]map[string]string {
	lines := strings.Split(strings.TrimSpace(data), "\n")

	// Extract headers
	headers := strings.Fields(lines[0])
	headerLengths := getSpaceAlignedHeaderLengths(lines[0])

	tasks := make(map[string][]map[string]string)
	var currentTaskName string
	// Process each subsequent line and fetch the table values for the corresponding header
	for _, line := range lines[1:] {
		fields := splitValueCharWise(line, headers, headerLengths)

		if len(fields) == len(headers) {
			// New task entry with all headers
			currentTaskName = fields["Task_Name"]
			tasks[currentTaskName] = append(tasks[currentTaskName], fields)
		} else if len(fields) < len(headers) {
			// Entry within same task for detailed output format
			if currentTaskName != "" {
				tasks[currentTaskName] = append(tasks[currentTaskName], fields)
			}
		}
	}

	return tasks
}

func ParseTaskStatusLogData(data string) map[string][]map[string]string {
	// Split the log data into lines
	lines := strings.Split(data, "\n")

	// Find the line where the task table starts
	var tableStartIndex int
	for i, line := range lines {
		if strings.HasPrefix(line, "Task_Name") {
			tableStartIndex = i
			break
		}
	}

	// Join the lines containing the task table
	tableData := strings.Join(lines[tableStartIndex:], "\n")

	// Parse the task table and get the data in map format
	tasks := parseTable(tableData)

	return tasks
}

func SendSignal(gpserviceCmd string, signal string) (CmdResult, error) {
	command := fmt.Sprintf(`ps ux | grep "[g]pservice %s" | awk '{print $2}' | xargs kill -%s`, gpserviceCmd, signal)

	genCmd := Command{
		cmdStr: "bash",
		args:   []string{"-c", command},
	}
	return runCmd(genCmd)
}

func RemoveANSICodes(str string) string {
	ansiEscape := regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
	return ansiEscape.ReplaceAllString(str, "")
}

func WaitForExpectedStdout(t *testing.T, stdout *bytes.Buffer, expectedText string) {
	startTime := time.Now()
	timeout := 10 * time.Second

	for !strings.Contains(stdout.String(), expectedText) {
		if time.Since(startTime) >= timeout {
			t.Fatalf("got %s, want %s", stdout, expectedText)
		}
	}
}

func RemoveCerts(t *testing.T) func() {
	dir := filepath.Dir(CertificateParams[1])
	newPath := filepath.Join(t.TempDir(), "test")

	err := os.Rename(dir, newPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	return func() {
		err = os.Rename(newPath, dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func ExecuteOnHost(host string, cmdStr string) (CmdResult, error) {
	// The cmdStr is split into the command and its arguments.
	parts := strings.Fields(cmdStr)
	cmd := parts[0]
	args := parts[1:]

	genCmd := Command{
		host:   host,
		cmdStr: cmd,
		args:   args,
	}
	return runCmd(genCmd)
}
