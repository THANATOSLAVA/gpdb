package testutil

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/utils/db"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

const (
	retryNum = 6
)

// GetTestDataPath returns path in testdata directory
func GetTestDataPath(filename string) string {
	gpsssrc, ok := os.LookupEnv("GPSS_SRC_PATH")
	if !ok {
		panic("GPSS_SRC_PATH environment variable not set")
	}
	configFile := path.Join(gpsssrc, "cmd/e2e/testdata", filename)
	if ConsumerType == string(HighLevelConsumer) {
		tmpConfigFile, err := convertConfigForHighLevel(configFile)
		if err != nil {
			panic(fmt.Sprintf("fail to covert config file: %v", err))
		}
		return tmpConfigFile
	}
	return configFile
}

func GetPath(filename string) string {
	gpsssrc, ok := os.LookupEnv("GPSS_SRC_PATH")
	if !ok {
		panic("GPSS_SRC_PATH environment variable not set")
	}
	return path.Join(gpsssrc, filename)
}

func convertConfigForHighLevel(configFile string) (tmpConfigFile string, err error) {
	jc, err := parse.OmniParseFileToJobConfig(configFile, nil)
	if nil != err {
		return
	}
	if nil == jc.ForeignSourceKafka {
		return "", errors.New("invalid kafka config file")
	}
	tmpConfigFile = path.Join("/tmp", path.Base(configFile))
	if jc.ForeignSourceKafka.Properties == nil {
		jc.ForeignSourceKafka.Properties = make(map[string]string)
	}
	jc.ForeignSourceKafka.Properties["group.id"] = "gpsse2e"
	jc.ForeignSourceKafka.Properties["auto.commit.interval.ms"] = "1"

	// Set poll timeout as at least 1s to avoid some flaky cases
	if jc.ForeignSourceKafka.Poll.Timeout < 1000 {
		jc.ForeignSourceKafka.Poll.Timeout = 1000
	}
	v3, err := parse.JobConfigToV3(jc)
	if nil != err {
		return
	}
	newContent, err := v3.Yaml()
	if nil != err {
		return
	}
	err = os.WriteFile(tmpConfigFile, newContent, 0644)
	return
}

func RecreateDatabase() {
	_ = DropDatabase()
	err := CreateDatabase()
	if err != nil {
		panic(fmt.Sprintf("Could not create testdb: %v", err))
	}
}

func queryActivity() string {
	sqls := "SELECT * from pg_stat_activity"
	cmd := exec.Command("psql", "-h", "127.0.0.1", "-U", "gpadmin", "testdb", "-c", sqls)
	rows, err := cmd.CombinedOutput()
	if err != nil {
		return err.Error()
	} else {
		return string(rows)
	}
}

func DropDatabase() error {
	for i := 1; i <= retryNum; i++ {
		err := exec.Command("dropdb", "-h", "127.0.0.1", "-U", "gpadmin", "testdb", "--if-exists").Run()
		if err == nil {
			break
		} else {
			fmt.Printf("Try dropdb testdb for the %d time(s), error message: %v\n", i, err)
			fmt.Printf("Active connections are:\n%s", queryActivity())
			if i == retryNum {
				return fmt.Errorf("Dropdb testdb %d time(s) failed, error message: %v\n", i, err)
			}
		}
	}
	return nil
}
func CreateDatabase() error {
	err := exec.Command("createdb", "-h", "127.0.0.1", "-U", "gpadmin", "testdb").Run()
	if err != nil {
		return fmt.Errorf("could not create testdb: %v", err)
	}
	return nil
}

// OpenTestDbConnection opens connection to testdb at 127.0.0.1:15432
func OpenTestDbConnection() db.GPDBConnection {
	RecreateDatabase()
	conn, err := db.OpenDBConn(context.Background(), db.NewDataSourceName("testdb", "gpadmin", "", "127.0.0.1", 15432, "testdb"))
	if err != nil {
		panic(fmt.Sprintf("Could not connect to database testdb: %v", err))
	}
	_, err = conn.Exec(`CREATE EXTENSION IF NOT EXISTS gpss;`)
	if err != nil {
		panic(fmt.Sprintf("Could not create gpss extension: %v", err))
	}
	return conn
}

// AssertQueryRuns executes SQL during test case setup
func AssertQueryRuns(connection db.GPDBConnection, query string) {
	if connection == nil {
		panic("connection is nil")
	}

	_, err := connection.Exec(query)
	if err != nil {
		panic(err)
	}
}

// SupportFunctionArgName returns true if gpdb supports udf arg name
func SupportFunctionArgName(connection db.GPDBConnection) bool {
	v, err := connection.GetGPDBVersion()
	if err != nil {
		gpss.Glogger.Errorf("error get version:%v", err)
		return false
	}
	return int(v.Major) >= 6
}

type schemaTable struct {
	Schemaname *string
	Tablename  *string
}

// DropExternalTables drops all external tables created by test cases.
func DropExternalTables(conn db.GPDBConnection) {
	tables := make([]schemaTable, 0)
	sql := `SELECT c.relname AS tablename, n.nspname as schemaname
	FROM pg_class c, pg_exttable e, pg_namespace n 
	WHERE c.oid = e.reloid 
	AND c.relnamespace = n.oid
	AND n.nspname != 'gp_toolkit'`
	err := conn.Select(&tables, sql)
	if err != nil {
		gpss.Glogger.Infof("select table name error %v", err)
	}
	for i := 0; i < len(tables); i++ {
		_, err := conn.Exec(fmt.Sprintf(`DROP EXTERNAL TABLE IF EXISTS "%s"."%s"`, *tables[i].Schemaname, *tables[i].Tablename))
		if err != nil {
			gpss.Glogger.Infof("drop table %s.%s error: %v", *tables[i].Schemaname, *tables[i].Tablename, err)
		}
	}
}

// DropKafkaHistoryTables drops all kafka history tables created by test cases.
func DropKafkaHistoryTables(conn db.GPDBConnection) {
	tables := make([]schemaTable, 0)
	sql := fmt.Sprintf("SELECT schemaname, tablename FROM pg_tables WHERE tablename LIKE 'gpkafka\\_%%'")
	err := conn.Select(&tables, sql)
	if err != nil {
		gpss.Glogger.Infof("select table name error %v", err)
	}
	for i := 0; i < len(tables); i++ {
		_, err := conn.Exec(fmt.Sprintf("DROP TABLE IF EXISTS  %s.%s", *tables[i].Schemaname, *tables[i].Tablename))
		if err != nil {
			gpss.Glogger.Infof("drop table %s.%s error: %v", *tables[i].Schemaname, *tables[i].Tablename, err)
		}
	}
}

// NewGpssConfig creates default gpss config with reuse and gpfdist certificate.
func NewGpssConfig(reuse bool) *common.Config {
	return &common.Config{
		ListenAddress: common.ListenConfig{
			Host: "127.0.0.1",
			Port: 5000,
		},
		Gpfdist: common.GpfdistConfig{
			Host:        "127.0.0.1",
			Port:        common.DefaultGpfdistPort,
			BindAddress: "0.0.0.0",
			ReuseTables: reuse,
		},
	}
}

// ReplaceAndCreateNewFile replaces the string in the given file and saves to a new file in the temporary directory,
// then returns the new file path.
func ReplaceAndCreateNewFile(baseFilePath string, old string, new string) (string, error) {
	input, err := os.ReadFile(baseFilePath)
	if err != nil {
		return "", err
	}

	lines := strings.Split(string(input), "\n")

	for i, line := range lines {
		lines[i] = strings.ReplaceAll(line, old, new)
	}
	output := strings.Join(lines, "\n")
	var f *os.File
	f, err = os.CreateTemp("", fmt.Sprintf("*%s", path.Ext(baseFilePath)))
	if err != nil {
		return "", err
	}
	err = f.Close()
	if err != nil {
		return "", err
	}
	err = os.WriteFile(f.Name(), []byte(output), 0644)
	if err != nil {
		return "", err
	}
	return f.Name(), nil
}

// WriteGpssConfigFile writes gpss config to file
func WriteGpssConfigFile(config *common.Config, file string) {
	f, err := os.Create(file)
	if err != nil {
		panic("Failed to create ssl config file")
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	_ = enc.Encode(&config)
}

func GetCoverageProfile() string {
	covPath := "/tmp/gpkafka_coverage"
	_ = os.MkdirAll(covPath, os.ModePerm)
	return fmt.Sprintf("%s/%v.cov", covPath, time.Now().UnixNano())
}

// WriteDataToFile writes messages to file
func WriteDataToFile(filepath string, messages []string) {
	os.Remove(filepath)
	f, err := os.Create(filepath)
	if err != nil {
		panic("Failed to create data file")
	}
	defer f.Close()
	if len(messages) == 0 {
		return
	}
	lines := len(messages) - 1

	for i := 0; i < lines; i++ {
		fmt.Fprintln(f, messages[i])
	}
	// Write last line without newline to avoid null records.
	fmt.Fprint(f, messages[lines])
}

// WriteDataToFileWithGBK writes messages in GBK encoding to file
func WriteDataToFileWithGBK(filepath string, messages []string) {
	os.Remove(filepath)
	f, err := os.Create(filepath)
	if err != nil {
		panic("Failed to create data file")
	}
	defer f.Close()
	if len(messages) == 0 {
		return
	}

	lines := len(messages) - 1
	for i := 0; i < lines; i++ {
		encoding_message, _ := Utf8ToGbk([]byte(messages[i]))
		fmt.Fprintln(f, encoding_message)
	}

	// Write last line without newline to avoid null records.
	last_encoding_message, _ := Utf8ToGbk([]byte(messages[lines]))
	fmt.Fprint(f, last_encoding_message)
}

// WriteDataToFileWithNewLineWithGBK writes messages in GBK encoding to file with a newline in the end of file
func WriteDataToFileWithNewLineWithGBK(filepath string, messages []string) {
	os.Remove(filepath)
	f, err := os.Create(filepath)
	if err != nil {
		panic("Failed to create data file")
	}
	defer f.Close()
	if len(messages) == 0 {
		return
	}
	lines := len(messages)

	for i := 0; i < lines; i++ {
		encoding_message, _ := Utf8ToGbk([]byte(messages[i]))
		fmt.Fprintln(f, encoding_message)
	}
}

// WriteDataToFileWithNewLine writes messages to file with a newline in the end of file
func WriteDataToFileWithNewLine(filepath string, messages []string) {
	os.Remove(filepath)
	f, err := os.Create(filepath)
	if err != nil {
		panic("Failed to create data file")
	}
	defer f.Close()
	if len(messages) == 0 {
		return
	}
	lines := len(messages)

	for i := 0; i < lines; i++ {
		fmt.Fprintln(f, messages[i])
	}
}

// CopyFile copies a file from srcName to dstName
func CopyFile(srcName, dstName string) error {
	fmt.Println("copy file:", srcName, " -> ", dstName)
	src, err := os.Open(srcName)
	if err != nil {
		return errors.New("Cannot open src File Name:" + srcName)
	}
	defer src.Close()
	dst, err := os.OpenFile(dstName, os.O_WRONLY|os.O_CREATE, 0644)
	if err != nil {
		return errors.New("Cannot create dst File Name:" + dstName)
	}
	defer dst.Close()
	_, err = io.Copy(dst, src)
	return err
}

type SystemDistroName int

const (
	SystemDistroNameUnknown = iota + 1
	Centos6
	Centos7
	Centos8
	Rocky8
	OEL8
	Ubuntu1804
)

const (
	RedHatReleaseFile = "/etc/redhat-release"
	OSReleaseFile     = "/etc/os-release"
)

// DetectSystemDistroName returns current operating system distro name
// The logic is copied from Distro.cmake
func DetectSystemDistroName() SystemDistroName {
	var distroName SystemDistroName
	if FileExists(RedHatReleaseFile) {
		distroName = detectCentOSDistroName()
	}
	if FileExists(OSReleaseFile) {
		content, err := os.ReadFile(OSReleaseFile)
		if err != nil {
			return SystemDistroNameUnknown
		}
		if ok := regexp.MustCompile("ID=ubuntu").Match(content); ok {
			if ok := regexp.MustCompile("VERSION_ID=\"18.04\"").Match(content); ok {
				return Ubuntu1804
			}
		}
		if ok := regexp.MustCompile("ID=\"ol\"").Match(content); ok {
			if ok := regexp.MustCompile("VERSION_ID=\"8.8\"").Match(content); ok {
				return OEL8
			}
		}
	}
	return distroName
}

// detectCentOSDistroName returns centos distro name
func detectCentOSDistroName() SystemDistroName {
	s, err := os.ReadFile(RedHatReleaseFile)
	if err != nil {
		return SystemDistroNameUnknown
	}
	if ok := regexp.MustCompile("CentOS release 6.*").Match(s); ok {
		return Centos6
	}
	if ok := regexp.MustCompile("CentOS Linux release 7.*").Match(s); ok {
		return Centos7
	}
	if ok := regexp.MustCompile("Red Hat Enterprise Linux.*release 7.*").Match(s); ok {
		return Centos7
	}
	if ok := regexp.MustCompile("CentOS Linux release 8.*").Match(s); ok {
		return Centos8
	}
	if ok := regexp.MustCompile("Rocky Linux release 8.*").Match(s); ok {
		return Rocky8
	}
	// We also need check os-release file to confirm the distro name
	if ok := regexp.MustCompile("Red Hat Enterprise Linux.*release 8.*").Match(s); ok {
		return Centos8
	}
	return SystemDistroNameUnknown
}

// FileExists returns true if path exists
func FileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil || os.IsExist(err)
}

// SupportRabbitMQ returns true if current operating system supports rabbitmq job
func SupportRabbitMQ() bool {
	distroName := DetectSystemDistroName()
	return distroName == Centos7 || distroName == Centos8 || distroName == Ubuntu1804
}

// SupportLDAP returns true if current operating system supports ldap service
func SupportLDAP() bool {
	distroName := DetectSystemDistroName()
	switch distroName {
	case Centos6, Centos7, OEL8, Rocky8:
		return true
	}
	return false
}

func Utf8ToGbk(s []byte) (string, error) {
	reader := transform.NewReader(bytes.NewReader(s), simplifiedchinese.GBK.NewEncoder())
	d, e := io.ReadAll(reader)
	if e != nil {
		return "", e
	}
	return string(d), nil
}

func HasFileWithPrefix(dir string, filePrefix string) bool {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), filePrefix) {
			return true
		}
	}
	return false
}

// SameFileIgnoreLineOrder return true if file1 and file2 contain same lines ignore line orders
// e.g.
// fileX:
//
//	a
//	b
//
// fileY:
//
//	b
//	a
//
// fileX and fileY are same because they contain same lines, although with different orders
func SameFileIgnoreLineOrder(file1, file2 string, sameLine func(string, string) (bool, error)) (bool, error) {
	linesOfFile1, err := readFileToLines(file1)
	if err != nil {
		return false, err
	}
	linesOfFile2, err := readFileToLines(file2)
	if err != nil {
		return false, err
	}
	if len(linesOfFile1) != len(linesOfFile2) {
		return false, nil
	}
	sort.Strings(linesOfFile1)
	sort.Strings(linesOfFile2)

	for i := 0; i < len(linesOfFile1); i++ {
		same, err := sameLine(linesOfFile1[i], linesOfFile2[i])
		if err != nil {
			return false, err
		}
		if !same {
			return false, nil
		}
	}
	return true, nil
}

func readFileToLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var lines []string
	r := bufio.NewReader(f)
	for {
		s, e := readLine(r)
		if e != nil {
			return lines, nil
		}
		lines = append(lines, s)
	}
}

func readLine(r *bufio.Reader) (string, error) {
	var (
		isPrefix       = true
		err      error = nil
		line, ln []byte
	)
	for isPrefix && err == nil {
		line, isPrefix, err = r.ReadLine()
		ln = append(ln, line...)
	}
	return string(ln), err
}

func CsvLineEqual(s1, s2 string) (bool, error) {
	return s1 == s2, nil
}

func JsonLineEqual(s1, s2 string) (bool, error) {
	m1 := map[string]interface{}{}
	m2 := map[string]interface{}{}
	if err := json.Unmarshal([]byte(s1), &m1); err != nil {
		return false, err
	}
	if err := json.Unmarshal([]byte(s2), &m2); err != nil {
		return false, err
	}
	return reflect.DeepEqual(m1, m2), nil
}

func CountConnections(pid, port int) (int, error) {
	var (
		script string
		bs     []byte
		count  int64
		noise  int64
		err    error
	)
	/*
		use lsof/netstat to count connections
		1. our e2e container doesn't have lsof command, so use netstat
		2. netstat on macOS doesn't support pid, so use lsof
	*/
	if commandAvailable("lsof") {
		script = fmt.Sprintf("lsof -p %d -a -i:%d -w|wc -l", pid, port)
		//  ignore the noise header line
		// 	there are 3 lines, but 2 connections actually in the following example
		// 	COMMAND   PID    USER   FD   TYPE   DEVICE SIZE/OFF NODE NAME
		//	gpss    20890 gpss   26u  IPv4 18717253      0t0  TCP 127.0.0.1:38884->127.0.0.1:9092 (ESTABLISHED)
		//	gpss    20890 gpss   29u  IPv4 18728067      0t0  TCP 10.117.190.125:64152->10.117.190.125:9092 (ESTABLISHED)
		noise = 1
	} else {
		script = fmt.Sprintf("netstat -nap 2>/dev/null | grep '%d/' | grep ':%d'|wc -l", pid, port)
	}
	if bs, err = exec.Command("bash", "-c", script).CombinedOutput(); err != nil {
		return 0, err
	}
	if count, err = strconv.ParseInt(strings.TrimSpace(string(bs)), 10, 64); err != nil {
		return 0, err
	}
	if count > 0 {
		count -= noise
	}
	return int(count), nil
}

func commandAvailable(command string) bool {
	return exec.Command("command", "-v", command).Run() == nil
}
