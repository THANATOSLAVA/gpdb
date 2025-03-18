package utils

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strings"
	"time"

	"google.golang.org/grpc/credentials/insecure"

	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/services"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/db"
	"google.golang.org/grpc"

	. "github.com/onsi/ginkgo"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
)

var ProjectPath = ""

func ParseConfigForTest(configFile string) *kafkaconfig.ForeignSourceJobConfig {
	data, err := os.ReadFile(configFile)
	if err != nil {
		Fail(err.Error())
	}
	jc, err := parse.OmniParseToJobConfig(data)
	if err != nil {
		Fail(err.Error())
	}
	if jc.ForeignSourceKafka == nil {
		Fail("invalid kafka config file")
	}
	return jc.ForeignSourceKafka
}

func ParseConfigForTestWithProperties(configFile string, properties map[string]string) *kafkaconfig.ForeignSourceJobConfig {
	jc, err := parse.OmniParseFileToJobConfig(configFile, properties)
	if err != nil {
		Fail(err.Error())
	}
	if jc.ForeignSourceKafka == nil {
		Fail("invalid kafka config file")
	}
	return jc.ForeignSourceKafka
}

func GetKafkaLoaderLog(output string) string {
	reg, _ := regexp.Compile("kafkaload.ErrCode: [0-9]")
	index := reg.FindStringIndex(output)
	if len(index) > 0 {
		return output[:index[0]]
	}
	return ""
}

func WaitStatus(jobID string, status string, timeout int) bool {
	statusChanged := false
	for i := 0; i < timeout; i++ {
		output, err := KafkaGetStatus(jobID)
		if err != nil {
			gpss.Glogger.Debugf("kafka get status failed: %v", err)
			break
		}
		if strings.Contains(output, status) {
			statusChanged = true
			break
		}
		time.Sleep(1 * time.Second)
	}
	return statusChanged
}
func GetStartOffsetFromLog(output string) []int {
	r, _ := regexp.Compile("Setup Worker:.: topic 'test.', partition ., offset ([0-9]*)")
	matches := r.FindAllString(output, -1)
	if matches == nil {
		Fail("can't get offset from log")
	}
	offsets := make([]int, len(matches))
	for _, m := range matches {
		var worker, topic, part, offset int
		_, _ = fmt.Sscanf(m, "Setup Worker:%d: topic 'test%d', partition %d, offset %d",
			&worker, &topic, &part, &offset)
		offsets[part] = offset
	}
	return offsets
}

type SchemaTable struct {
	Schemaname string
	Tablename  string
}

func GetExternalTableCount(schema string) int {
	count := 0
	sql := fmt.Sprintf(`SELECT count(*) FROM
		pg_class c, pg_exttable e, pg_namespace n
		WHERE c.oid = e.reloid
		AND c.relnamespace = n.oid
		AND n.nspname = '%s';
	`, schema)
	if err := TestdbConn.Get(&count, sql); err != nil {
		gpss.Glogger.Errorf("get external table count error: %v", err)
	}
	return count
}

func GetExternalTables(conn db.GPDBConnection) ([]SchemaTable, error) {
	tables := make([]SchemaTable, 0)
	sql := `SELECT c.relname AS tablename, n.nspname as schemaname
	FROM pg_class c, pg_exttable e, pg_namespace n 
	WHERE c.oid = e.reloid 
	AND c.relnamespace = n.oid 
	AND c.relname LIKE 'gpkafkaloadext_%%'`
	err := conn.Select(&tables, sql)
	return tables, err
}

func DropExternalTables(conn db.GPDBConnection) {
	tables, err := GetExternalTables(conn)
	if err != nil {
		gpss.Glogger.Infof("select table name error %v", err)
		return
	}
	for i := 0; i < len(tables); i++ {
		_, err := conn.Exec(fmt.Sprintf("DROP EXTERNAL TABLE IF EXISTS %s CASCADE",
			db.GetQuotedSchemaTable(tables[i].Schemaname, tables[i].Tablename)))
		if err != nil {
			gpss.Glogger.Infof("drop table %s.%s error: %v", tables[i].Schemaname, tables[i].Tablename, err)
		}
	}
}

func DropHistoryTables(conn db.GPDBConnection) {
	tables := make([]SchemaTable, 0)
	sql := fmt.Sprintf("SELECT schemaname, tablename FROM pg_tables WHERE tablename LIKE 'gpkafka\\_%%'")
	err := conn.Select(&tables, sql)
	if err != nil {
		gpss.Glogger.Infof("select table name error %v", err)
	}
	for i := 0; i < len(tables); i++ {
		_, err := conn.Exec(fmt.Sprintf(`DROP TABLE IF EXISTS  "%s"."%s"`, tables[i].Schemaname, tables[i].Tablename))
		if err != nil {
			gpss.Glogger.Infof("drop table %s.%s error: %v", tables[i].Schemaname, tables[i].Tablename, err)
		}
	}
}

func GetConfigPath(configFile string) string {
	return path.Join(ProjectPath, "kafkaload/config", configFile)
}

func GetTestData(datafile string) string {
	return path.Join(ProjectPath, "kafkaload/end2end/testdata", datafile)
}

func GetCoveragePath(configFile string) string {
	covPath := "/tmp/gpkafka_coverage"
	return path.Join(covPath, configFile)
}

func ConvertToCsvString(columns []string) string {
	buffer := bytes.Buffer{}
	w := csv.NewWriter(&buffer)
	_ = w.Write(columns)
	w.Flush()
	return buffer.String()
}

func WaitGpssPortFree() {
	// wait until gpss is fully started
	for {
		conn, err := net.Dial("tcp", fmt.Sprintf("%s:5000", GpssHost))
		if err != nil {
			if conn != nil {
				conn.Close()
			} else {
				break
			}
		}
		time.Sleep(time.Millisecond * 100)
	}
}

func WaitForKafkaPartitionEOFByServer(jobid string, partid int, offset int64, serverAddr string) {
	conn, err := grpc.Dial(serverAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		Fail(err.Error())
	}
	cli := api.NewJobServiceClient(conn)
	for {
		resp, err := cli.GetJobPartitionStatus(context.Background(), &api.GetJobPartitionStatusRequest{
			JobId:       jobid,
			PartitionId: int32(partid),
		})
		if err != nil {
			Fail(err.Error())
		}

		// TODO lack of checking status is nil or not
		if resp.Eof && resp.Offset == offset {
			return
		}
		time.Sleep(time.Millisecond * 100)
	}
}

func WaitForKafkaPartitionEOF(jobid string, partid int, offset int64) {
	serverAddr := fmt.Sprintf("%s:5000", GpssHost)
	WaitForKafkaPartitionEOFByServer(jobid, partid, offset, serverAddr)
}

// WaitForJobStarted wait for jobName starting and returns jobID if job is started
func WaitForJobStarted(jobName string) (jobID string, err error) {

	conn, err := grpc.Dial(fmt.Sprintf("%s:5000", GpssHost), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	cli := api.NewJobServiceClient(conn)
	for {
		resp, err := cli.ListJobs(context.Background(), &api.ListJobRequest{})
		if err != nil {
			return "", err
		}
		found := false
		for _, jobInfo := range resp.JobInfos {
			if jobName == jobInfo.Name {
				found = true
				jobID = jobInfo.Id
				break
			}
		}
		if found {
			resp, err := cli.GetJobStatus(context.Background(), &api.GetJobStatusRequest{
				JobIdentifier: &api.JobIdentifier{Unit: &api.JobIdentifier_JobName{JobName: jobName}},
			})
			if err != nil {
				return "", err
			}
			if resp.Status.Code != api.JobStatusCode_JOB_STOPPED {
				return jobID, nil
			}
		}

		time.Sleep(time.Millisecond * 100)
	}
}

func GenDropTableSQL(tableName string) string {
	return fmt.Sprintf("DROP TABLE IF EXISTS %s;", tableName)
}

func RunCommand(name string, args ...string) string {
	command := exec.Command(name, args...)
	outputData, err := command.CombinedOutput()
	if err != nil {
		errmsg := fmt.Sprintf("%s %v\n%v", name, args, err)
		Fail(errmsg)
	}
	output := string(outputData)
	gpss.Glogger.Debug(output)
	return output
}

func init() {
	// logger for kafkaload unit test
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpkafkaLoad, Dir: "./"})
	gpss.InitGlobalLogger(l)
}
