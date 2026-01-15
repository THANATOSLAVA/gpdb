package utils_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/testutils"

	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestCheckIfPortFree(t *testing.T) {
	testhelper.SetupTestLogger()
	t.Run("returns no error when port not in use", func(t *testing.T) {
		_, err := utils.CheckIfPortFree("localhost", "9946")
		if err != nil {
			t.Fatalf("Got error %v, expected no error", err)
		}
	})
	t.Run("returns error when port not in use", func(t *testing.T) {
		portNum := "9946"
		hostName := "localhost"
		strErr := "bind: address already in use"
		listener, err := net.Listen("tcp", fmt.Sprintf("%s:%s", hostName, portNum))
		if err != nil {
			t.Fatalf("Failed to create test listener on port %s:%s", hostName, portNum)
		}
		defer func() { _ = listener.Close() }()

		_, err = utils.CheckIfPortFree(hostName, portNum)
		if err == nil || !strings.Contains(err.Error(), strErr) {
			t.Fatalf("Got error %v, expected:%sr", err, strErr)
		}
	})
}

func TestGetListDifference(t *testing.T) {
	testhelper.SetupTestLogger()
	t.Run("returns correct diff when both lists are same", func(t *testing.T) {
		list1 := []string{"s1", "s2", "s3"}
		list2 := []string{"s1", "s2", "s3"}
		var expResult []string
		result := utils.GetListDifference(list1, list2)
		if !reflect.DeepEqual(result, expResult) {
			t.Fatalf("got:%v, expected:%v", result, list1)
		}
	})
	t.Run("returns correct diff when list1 and list2 has some common elements", func(t *testing.T) {
		list1 := []string{"s1", "s2", "s3"}
		list2 := []string{"s1", "s2"}
		expResult := []string{"s3"}
		result := utils.GetListDifference(list1, list2)
		if !reflect.DeepEqual(result, expResult) {
			t.Fatalf("got:%v, expected:%v", result, list1)
		}
	})
	t.Run("returns correct diff when list2 has some extra elements", func(t *testing.T) {
		list1 := []string{"s1", "s2", "s3"}
		list2 := []string{"s2", "s1", "s4", "s5"}
		expResult := []string{"s3"}
		result := utils.GetListDifference(list1, list2)
		if !reflect.DeepEqual(result, expResult) {
			t.Fatalf("got:%v, expected:%v", result, list1)
		}
	})
	t.Run("returns correct diff when list2 has no elements", func(t *testing.T) {
		list1 := []string{"s1", "s2", "s3"}
		list2 := []string{}
		expResult := list1
		result := utils.GetListDifference(list1, list2)
		if !reflect.DeepEqual(result, expResult) {
			t.Fatalf("got:%v, expected:%v", result, list1)
		}
	})
	t.Run("returns correct diff when list2 has some extra elements", func(t *testing.T) {
		list1 := []string{}
		list2 := []string{"s1", "s2", "s4", "s5"}
		expResult := list1
		result := utils.GetListDifference(list1, list2)
		if len(expResult) != 0 {
			t.Fatalf("got:%v, expected:%v", result, list1)
		}
	})
}

func TestWriteLinesToFile(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("succesfully writes to the file", func(t *testing.T) {
		filename := filepath.Join(os.TempDir(), "test")
		defer func() { _ = os.Remove(filename) }()

		lines := []string{"line1", "line2", "line3"}
		err := utils.WriteLinesToFile(filename, lines)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		expected := strings.Join(lines, "\n")
		testutils.AssertFileContents(t, filename, expected)
	})

	t.Run("errors out when not able to create the file", func(t *testing.T) {
		file, err := os.CreateTemp("", "")
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}
		defer func() { _ = os.Remove(file.Name()) }()

		err = os.Chmod(file.Name(), 0000)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		err = utils.WriteLinesToFile(file.Name(), []string{})

		expectedErr := os.ErrPermission
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}
	})

	t.Run("errors out when not able to write to the file", func(t *testing.T) {
		utils.System.Create = func(name string) (*os.File, error) {
			_, writer, _ := os.Pipe()
			_ = writer.Close()

			return writer, nil
		}
		defer utils.ResetSystemFunctions()

		err := utils.WriteLinesToFile("", []string{})

		expectedErr := os.ErrClosed
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}
	})
}

func TestAppendLinesToFile(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("succesfully appends to the file", func(t *testing.T) {
		file, err := os.CreateTemp("", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer func() { _ = os.Remove(file.Name()) }()

		existingLines := []string{"line1", "line2", "line3"}
		_, err = file.WriteString(strings.Join(existingLines, "\n"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		newLines := []string{"line4", "line5", "line6"}
		err = utils.AppendLinesToFile(file.Name(), newLines)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		expected := strings.Join(append(existingLines, newLines...), "\n")
		testutils.AssertFileContents(t, file.Name(), expected)
	})

	t.Run("creates the file when it does not exist", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "foobar")

		lines := []string{"line1", "line2", "line3"}
		err := utils.AppendLinesToFile(filename, lines)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expected := fmt.Sprintf("\n%s\n", strings.Join(lines, "\n"))
		testutils.AssertFileContents(t, filename, expected)
	})

	t.Run("when fails to open the file", func(t *testing.T) {
		expectedErr := errors.New("error")
		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		err := utils.AppendLinesToFile("", []string{})
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}
	})

	t.Run("when fails to write to the file", func(t *testing.T) {
		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			_, writer, _ := os.Pipe()
			_ = writer.Close()

			return writer, nil
		}
		defer utils.ResetSystemFunctions()

		expectedErr := os.ErrClosed
		err := utils.AppendLinesToFile("", []string{})
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}
	})
}

func TestGetHostAddrsNoLoopback(t *testing.T) {
	testhelper.SetupTestLogger()
	t.Run("returns the correct address without loopback", func(t *testing.T) {
		utils.System.InterfaceAddrs = func() ([]net.Addr, error) {
			_, addr1, _ := net.ParseCIDR("192.0.1.0/24")
			_, addr2, _ := net.ParseCIDR("2001:db8::/32")
			_, loopbackAddrIp4, _ := net.ParseCIDR("127.0.0.1/8")
			_, loopbackAddrIp6, _ := net.ParseCIDR("::1/128")

			return []net.Addr{addr1, addr2, loopbackAddrIp4, loopbackAddrIp6}, nil
		}
		defer utils.ResetSystemFunctions()

		result, err := utils.GetHostAddrs(false)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		expected := []string{"192.0.1.0/24", "2001:db8::/32"}
		if !reflect.DeepEqual(result, expected) {
			t.Fatalf("got %v, want %v", result, expected)
		}
	})

	t.Run("returns the correct address with loopback", func(t *testing.T) {
		utils.System.InterfaceAddrs = func() ([]net.Addr, error) {
			_, addr1, _ := net.ParseCIDR("192.0.1.0/24")
			_, addr2, _ := net.ParseCIDR("2001:db8::/32")
			_, loopbackAddrIp4, _ := net.ParseCIDR("127.0.0.1/8")
			_, loopbackAddrIp6, _ := net.ParseCIDR("::1/128")

			return []net.Addr{addr1, addr2, loopbackAddrIp4, loopbackAddrIp6}, nil
		}
		defer utils.ResetSystemFunctions()

		result, err := utils.GetHostAddrs(true)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		expected := []string{"192.0.1.0/24", "2001:db8::/32", "127.0.0.0/8", "::1/128"}
		if !reflect.DeepEqual(result, expected) {
			t.Fatalf("got %v, want %v", result, expected)
		}
	})

	t.Run("errors out when not able to get the host address", func(t *testing.T) {
		expectedErr := errors.New("error")
		utils.System.InterfaceAddrs = func() ([]net.Addr, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		_, err := utils.GetHostAddrs(false)
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}
	})
}

func TestReadEntriesFromFile(t *testing.T) {
	// Create a temporary test file
	tempFile, err := os.CreateTemp("", "testfile.txt")
	if err != nil {
		t.Fatalf("error creating temporary file: %v", err)
	}
	defer func() { _ = os.Remove(tempFile.Name()) }()

	// Write some content to the temporary file
	content := "line 1\nline 2\nline 3"
	_, err = tempFile.WriteString(content)
	if err != nil {
		t.Fatalf("error writing to temporary file: %v", err)
	}
	_ = tempFile.Close()

	// Test case 1: file exists and contains entries
	t.Run("file exists and contains entries", func(t *testing.T) {
		entries, err := utils.ReadEntriesFromFile(tempFile.Name())
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		expectedEntries := []string{"line 1", "line 2", "line 3"}
		if !reflect.DeepEqual(entries, expectedEntries) {
			t.Fatalf("expected entries %v, got %v", expectedEntries, entries)
		}
	})

	// Test case 2: file exists but is empty
	t.Run("file exists but is empty", func(t *testing.T) {
		emptyFile, err := os.CreateTemp("", "emptyfile.txt")
		if err != nil {
			t.Fatalf("error creating temporary file: %v", err)
		}
		defer func() { _ = os.Remove(emptyFile.Name()) }()
		_ = emptyFile.Close()

		emptyEntries, err := utils.ReadEntriesFromFile(emptyFile.Name())
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if len(emptyEntries) != 0 {
			t.Fatalf("expected empty entries, got %v", len(emptyEntries))
		}
	})

	// Test case 3: file doesn't exist
	t.Run("file doesnt exist", func(t *testing.T) {
		_, err = utils.ReadEntriesFromFile("nonexistentfile.txt")
		if err == nil {
			t.Fatalf("expected an error, got none")
		}

		// Test case 4: error while reading file
		_, err = utils.ReadEntriesFromFile("/root/forbidden.txt")
		if err == nil {
			t.Fatalf("expected an error, got none")
		}
	})
}

func TestRemoveDirContents(t *testing.T) {
	t.Run("directory does not exist", func(t *testing.T) {
		dir := t.TempDir()
		_ = os.RemoveAll(dir)

		expectedErr := os.ErrNotExist
		err := utils.RemoveDirContents(dir)
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}
	})

	t.Run("when directory is empty", func(t *testing.T) {
		dir := t.TempDir()

		err := utils.RemoveDirContents(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("succesfully removes the contents", func(t *testing.T) {
		dir := t.TempDir()
		for i := 0; i < 10; i++ {
			_, err := os.Create(filepath.Join(dir, fmt.Sprintf("file%d", i)))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		}

		err := utils.RemoveDirContents(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(files) != 0 {
			t.Errorf("expected not files to be present")
		}
	})
}

func TestCheckPid(t *testing.T) {
	t.Run("checkpid returns true", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		pid := os.Getpid()
		check := utils.CheckPid(pid)

		if check == false {
			t.Fatalf("Unexpected error, pid should be running")
		}

		expectedErr := fmt.Sprintf("Process %d is already running!", pid)
		testutils.AssertLogMessage(t, logfile, expectedErr)
	})

	t.Run("Checkpid failure case", func(t *testing.T) {
		pid := rand.Int()
		check := utils.CheckPid(pid)

		if check == true {
			t.Fatalf("Unexpected error, pid should not be running")
		}
	})
}

func TestIsAddressLocal(t *testing.T) {
	t.Run("checks if the address belongs to localhost when IP is provided", func(t *testing.T) {
		address := "192.0.2.0"
		_, addr, _ := net.ParseCIDR(address + "/24")

		utils.System.InterfaceAddrs = func() ([]net.Addr, error) {
			_, addr1, _ := net.ParseCIDR("192.0.1.0/24")
			_, addr2, _ := net.ParseCIDR("2001:db8::/32")

			return []net.Addr{addr1, addr2, addr}, nil
		}
		defer utils.ResetSystemFunctions()

		result, err := utils.IsAddressLocal(address)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		if !result {
			t.Errorf("expected true, got %t", result)
		}
	})

	t.Run("checks if the address belongs to localhost when loopback address is provided", func(t *testing.T) {
		address := "127.0.0.1"

		utils.System.InterfaceAddrs = func() ([]net.Addr, error) {
			_, addr1, _ := net.ParseCIDR("192.0.1.0/24")
			_, addr2, _ := net.ParseCIDR("2001:db8::/32")

			return []net.Addr{addr1, addr2}, nil
		}
		defer utils.ResetSystemFunctions()

		result, err := utils.IsAddressLocal(address)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		if !result {
			t.Errorf("expected true, got %t", result)
		}
	})

	t.Run("checks if the address belongs to localhost when hostname is provided", func(t *testing.T) {
		address := "192.0.2.0"
		hostname := "foobar"
		_, addr, _ := net.ParseCIDR(address + "/24")

		utils.System.InterfaceAddrs = func() ([]net.Addr, error) {
			_, addr1, _ := net.ParseCIDR("192.0.1.0/24")
			_, addr2, _ := net.ParseCIDR("2001:db8::/32")

			return []net.Addr{addr1, addr2, addr}, nil
		}
		utils.System.LookupIP = func(host string) ([]net.IP, error) {
			if host == hostname {
				return []net.IP{addr.IP}, nil
			}

			return nil, nil
		}
		defer utils.ResetSystemFunctions()

		result, err := utils.IsAddressLocal(hostname)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		if !result {
			t.Errorf("expected true, got %t", result)
		}
	})

	t.Run("when the address does not belong to localhost", func(t *testing.T) {
		address := "192.0.2.0"
		utils.System.InterfaceAddrs = func() ([]net.Addr, error) {
			_, addr1, _ := net.ParseCIDR("192.0.1.0/24")
			_, addr2, _ := net.ParseCIDR("2001:db8::/32")

			return []net.Addr{addr1, addr2}, nil
		}
		defer utils.ResetSystemFunctions()

		result, err := utils.IsAddressLocal(address)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		if result {
			t.Errorf("expected false, got %t", result)
		}
	})

	t.Run("when fails to get local interface addresses", func(t *testing.T) {
		address := "192.0.2.0"

		expectedErr := errors.New("error")
		utils.System.InterfaceAddrs = func() ([]net.Addr, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		_, err := utils.IsAddressLocal(address)
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "failed to get local host addresses:"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("when fails to get host resolved addresses", func(t *testing.T) {
		hostname := "foobar"

		expectedErr := errors.New("error")
		utils.System.InterfaceAddrs = func() ([]net.Addr, error) {
			return nil, nil
		}
		utils.System.LookupIP = func(host string) ([]net.IP, error) {
			if host == hostname {
				return nil, expectedErr
			}

			return nil, nil
		}
		defer utils.ResetSystemFunctions()

		_, err := utils.IsAddressLocal(hostname)
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := fmt.Sprintf("failed to lookup IP addresses for host %s:", hostname)
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}
	})
}

func TestWaitForCondition(t *testing.T) {
	checkInterval := 10 * time.Millisecond
	timeout := 100 * time.Millisecond
	errMessage := "test condition"

	t.Run("returns no error when the condition is met", func(t *testing.T) {
		condition := func() bool {
			return true
		}

		err := utils.WaitForCondition(condition, errMessage, checkInterval, timeout)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("returns error when the condition is not met within the timeout", func(t *testing.T) {
		condition := func() bool {
			return false
		}

		expectedErrString := fmt.Sprintf("timeout reached: %s", errMessage)
		err := utils.WaitForCondition(condition, errMessage, checkInterval, timeout)
		if err.Error() != expectedErrString {
			t.Errorf("got %v, want %s", err, expectedErrString)
		}
	})
}
