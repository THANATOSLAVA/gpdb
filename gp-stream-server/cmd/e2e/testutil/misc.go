package testutil

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/utils/db"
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

func convertConfigForHighLevel(configFile string) (tmpConfigFile string, err error) {
	jc, err := parse.OmniParseFileToJobConfig(configFile, nil)
	if nil != err {
		return
	}
	if nil == jc.Kafka {
		return "", errors.New("invalid kafka config file")
	}
	tmpConfigFile = path.Join("/tmp", path.Base(configFile))

	// For multiple outputs case, we can't convert it to pb now. so just append property
	outputs := jc.Kafka.GetOutputs()
	if len(outputs) > 1 {
		var input []byte
		input, err = ioutil.ReadFile(configFile)
		if err != nil {
			return "", err
		}

		lines := strings.Split(string(input), "\n")
		lines = append(lines, "   PROPERTIES:")
		lines = append(lines, "      group.id: gpsse2e")
		lines = append(lines, "      auto.commit.interval.ms: 1")
		WriteDataToFile(tmpConfigFile, lines)
		return
	}
	if jc.Kafka.Properties == nil {
		jc.Kafka.Properties = make(map[string]string)
	}
	jc.Kafka.Properties["group.id"] = "gpsse2e"
	jc.Kafka.Properties["auto.commit.interval.ms"] = "1"

	pb, err := common.JobConfig2SubmitJobRequest(jc)
	if nil != err {
		return
	}
	// pb to yaml content
	newContent, err := parse.Pb2Yaml(pb)
	if nil != err {
		return
	}

	err = ioutil.WriteFile(tmpConfigFile, newContent, 0644)
	return
}

// OpenTestDbConnection opens connection to testdb at 127.0.0.1:15432
func OpenTestDbConnection() db.GPDBConnection {
	_ = exec.Command("dropdb", "-h", "127.0.0.1", "-U", "gpadmin", "testdb").Run()
	err := exec.Command("createdb", "-h", "127.0.0.1", "-U", "gpadmin", "testdb").Run()
	if err != nil {
		panic(fmt.Sprintf("Could not create testdb: %v", err))
	}
	conn, err := db.OpenDBConn("testdb", "gpadmin", "", "127.0.0.1", 15432)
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
	input, err := ioutil.ReadFile(baseFilePath)
	if err != nil {
		return "", err
	}

	lines := strings.Split(string(input), "\n")

	for i, line := range lines {
		lines[i] = strings.ReplaceAll(line, old, new)
	}
	output := strings.Join(lines, "\n")
	var f *os.File
	f, err = ioutil.TempFile("", fmt.Sprintf("*%s", path.Ext(baseFilePath)))
	if err != nil {
		return "", err
	}
	err = f.Close()
	if err != nil {
		return "", err
	}
	err = ioutil.WriteFile(f.Name(), []byte(output), 0644)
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
	return fmt.Sprintf("/tmp/gpkafka_coverage/%v.cov", time.Now().UnixNano())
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
