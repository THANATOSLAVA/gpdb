package utils

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/iohelper"
)

var (
	System = InitializeSystemFunctions()
)

type SystemFunctions struct {
	CurrentUser             func() (*user.User, error)
	InterfaceAddrs          func() ([]net.Addr, error)
	LookupIP                func(host string) ([]net.IP, error)
	Open                    func(name string) (*os.File, error)
	OpenFile                func(name string, flag int, perm os.FileMode) (*os.File, error)
	Create                  func(name string) (*os.File, error)
	WriteFile               func(name string, data []byte, perm fs.FileMode) error
	ExecCommand             func(name string, arg ...string) *exec.Cmd
	ExecCommandContext      func(ctx context.Context, name string, arg ...string) *exec.Cmd
	Getuid                  func() int
	Stat                    func(name string) (os.FileInfo, error)
	Getgid                  func() int
	Remove                  func(name string) error
	RemoveAll               func(path string) error
	ReadFile                func(name string) ([]byte, error)
	GetHostName             func() (name string, err error)
	OSExit                  func(code int)
	Sleep                   func(d time.Duration)
	CurrentTime             func() time.Time
	Kill                    func(pid int, signum syscall.Signal) (err error)
	FindProcess             func(pid int) (*os.Process, error)
	FileExistsAndIsReadable func(filename string) bool
	TimeAfter               func(d time.Duration) <-chan time.Time
	UserHomeDir             func() (string, error)
}

func InitializeSystemFunctions() *SystemFunctions {
	return &SystemFunctions{
		CurrentUser:             user.Current,
		InterfaceAddrs:          net.InterfaceAddrs,
		LookupIP:                net.LookupIP,
		Open:                    os.Open,
		OpenFile:                os.OpenFile,
		Create:                  os.Create,
		WriteFile:               os.WriteFile,
		ExecCommand:             exec.Command,
		ExecCommandContext:      exec.CommandContext,
		Getuid:                  os.Geteuid,
		Stat:                    os.Stat,
		Getgid:                  os.Getgid,
		Remove:                  os.Remove,
		RemoveAll:               os.RemoveAll,
		ReadFile:                os.ReadFile,
		GetHostName:             os.Hostname,
		OSExit:                  os.Exit,
		Sleep:                   time.Sleep,
		CurrentTime:             time.Now,
		Kill:                    syscall.Kill,
		FindProcess:             os.FindProcess,
		FileExistsAndIsReadable: iohelper.FileExistsAndIsReadable,
		TimeAfter:               time.After,
		UserHomeDir:             os.UserHomeDir,
	}
}

func ResetSystemFunctions() {
	System = InitializeSystemFunctions()
}

/*
WriteLinesToFile creates a new file with the given contents.
If a file with the name already exists, overwrites the file with new contents.
Takes lines to be written as input and updates to the file by adding \n's.
*/
func WriteLinesToFile(filename string, lines []string) error {
	file, err := System.Create(filename)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	content := fmt.Sprintln(strings.Join(lines, "\n"))
	_, err = file.WriteString(content)
	if err != nil {
		return err
	}

	return nil
}

// AppendLinesToFile appends the given lines to the specified file.
// If the file does not exist, it will be created.
func AppendLinesToFile(filename string, lines []string) error {
	file, err := System.OpenFile(filename, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0644)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	content := fmt.Sprintf("\n%s\n", strings.Join(lines, "\n"))
	_, err = file.WriteString(content)
	if err != nil {
		return err
	}

	return nil
}

func GetHostAddrs(includeLoopback bool) ([]string, error) {
	var addrs []string
	ipAddresses, err := System.InterfaceAddrs()
	if err != nil {
		return nil, err
	}

	for _, ip := range ipAddresses {
		if ipnet, ok := ip.(*net.IPNet); ok {
			if includeLoopback || !ipnet.IP.IsLoopback() {
				addrs = append(addrs, ip.String())
			}
		}
	}

	return addrs, nil
}

/*
GetAllAddresses returns list of all IP addresses for all interfaces for the host
Adds 0.0.0 and "::" to the list
IPV6 addresses are appended with %interface-name to make them routable
*/
func GetAllAddresses() (ipList []string, err error) {
	ipList = []string{"", "0.0.0.0", "::"}
	// Get a list of network interfaces and their addresses
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("error getting list of interfaces to check port in use:%v", err)
	}
	// Get addresses for each interface
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {

			return nil, fmt.Errorf("error getting list of addresses for interface %s. Error:%v", iface.Name, err)
		}
		for _, addr := range addrs {
			switch v := addr.(type) {
			case *net.IPNet:
				ip := v.IP
				if ip != nil {
					if ip.To4() != nil {
						// if it's an IPv4 address
						ipList = append(ipList, ip.String())
					} else {
						// it's an IPv6 address, append interface name to make it routable
						ipList = append(ipList, fmt.Sprintf("%s%%%s", ip.String(), iface.Name))
					}
				}
			}

		}
	}
	return ipList, nil
}

/*
CheckIfPortFree returns error if port is not available otherwise returns nil
*/
func CheckIfPortFree(ip string, port string) (bool, error) {
	if ip == "" {
		// to detect if socket created without specifying hostname
		// listen fails to detect when the netcat ran without hostname
		_, err := net.Dial("tcp", net.JoinHostPort(ip, port))
		if err != nil {
			return true, nil
		} else {
			return false, fmt.Errorf("able to dial on port: %s, port is already open", port)
		}
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(ip, port))
	if err != nil {
		return false, err
	}
	defer func() { _ = listener.Close() }()
	return true, nil
}

// ReadEntriesFromFile reads the entries from a file and returns them as a slice of strings.
func ReadEntriesFromFile(filename string) ([]string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	var entries []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			entries = append(entries, line)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return entries, nil
}

// RemoveDirContents removes all the contents of a directory.
func RemoveDirContents(dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	for _, file := range files {
		err = os.RemoveAll(filepath.Join(dir, file.Name()))
		if err != nil {
			return err
		}
	}

	return nil
}

func CheckPid(pid int) bool {

	proc, _ := os.FindProcess(int(pid))
	if !errors.Is(proc.Signal(syscall.Signal(0)), os.ErrProcessDone) {
		gplog.Debug("Process %d is already running!\n", proc.Pid)
		return true
	}
	return false

}

func IsAddressLocal(address string) (bool, error) {
	localAddrs, err := System.InterfaceAddrs()
	if err != nil {
		return false, fmt.Errorf("failed to get local host addresses: %w", err)
	}

	ipsToCheck := []net.IP{}
	if ip := net.ParseIP(address); ip != nil {
		ipsToCheck = append(ipsToCheck, ip)
	} else {
		ips, err := System.LookupIP(address)
		if err != nil {
			return false, fmt.Errorf("failed to lookup IP addresses for host %s: %w", address, err)
		}
		ipsToCheck = append(ipsToCheck, ips...)
	}

	for _, ip := range ipsToCheck {
		if ip.IsLoopback() {
			return true, nil
		}

		for _, addr := range localAddrs {
			var localIP net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				localIP = v.IP
			case *net.IPAddr:
				localIP = v.IP
			}

			if localIP.Equal(ip) {
				return true, nil
			}
		}
	}

	return false, nil
}

func WaitForCondition(condition func() bool, errMessage string, checkInterval, timeout time.Duration) error {
	timeoutCh := System.TimeAfter(timeout)

	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if condition() {
				return nil
			}
		case <-timeoutCh:
			return fmt.Errorf("timeout reached: %s", errMessage)
		}
	}
}
