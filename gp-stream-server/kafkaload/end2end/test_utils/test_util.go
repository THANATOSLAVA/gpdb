package utils

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io/ioutil"
	"net"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"

	"github.com/pivotal/gp-stream-server/utils/db"
	"google.golang.org/grpc"

	"github.com/pkg/errors"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/kafkaload"
)

var ProjectPath = ""

func ParseConfigForTest(configFile string) *kafkaconfig.Config {
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		Fail(err.Error())
	}
	config, err := kafkaconfig.ParseConfig(data)
	if err != nil {
		Fail(err.Error())
	}
	return config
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
			gplog.Debug("kafka get status failed: %v", err)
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
		fmt.Sscanf(m, "Setup Worker:%d: topic 'test%d', partition %d, offset %d",
			&worker, &topic, &part, &offset)
		offsets[part] = offset
	}
	return offsets
}

type SchemaTable struct {
	Schemaname *string
	Tablename  *string
}

func GetExternalTableCount(schema string) int {
	count := 0
	sql := fmt.Sprintf(`SELECT count(*) FROM
		pg_class c, pg_exttable e, pg_namespace n
		WHERE c.oid = e.reloid
		AND c.relnamespace = n.oid
		AND n.nspname = '%s';
	`, schema)
	TestdbConn.Get(&count, sql)
	return count
}

func DropExternalTables(conn db.GPDBConnection) {
	tables := make([]SchemaTable, 0)
	sql := `SELECT c.relname AS tablename, n.nspname as schemaname
	FROM pg_class c, pg_exttable e, pg_namespace n 
	WHERE c.oid = e.reloid 
	AND c.relnamespace = n.oid 
	AND c.relname LIKE 'gpkafkaloadext_%%'`
	err := conn.Select(&tables, sql)
	if err != nil {
		gplog.Info("select table name error %v", err)
	}
	for i := 0; i < len(tables); i++ {
		_, err := conn.Exec(fmt.Sprintf("DROP EXTERNAL TABLE IF EXISTS  %s",
			db.GetQuotedSchemaTable(*tables[i].Schemaname, *tables[i].Tablename)))
		if err != nil {
			gplog.Info("drop table %s.%s error: %v", *tables[i].Schemaname, *tables[i].Tablename, err)
		}
	}
}

func DropHistoryTables(conn db.GPDBConnection) {
	tables := make([]SchemaTable, 0)
	sql := fmt.Sprintf("SELECT schemaname, tablename FROM pg_tables WHERE tablename LIKE 'gpkafka\\_%%'")
	err := conn.Select(&tables, sql)
	if err != nil {
		gplog.Info("select table name error %v", err)
	}
	for i := 0; i < len(tables); i++ {
		_, err := conn.Exec(fmt.Sprintf(`DROP TABLE IF EXISTS  "%s"."%s"`, *tables[i].Schemaname, *tables[i].Tablename))
		if err != nil {
			gplog.Info("drop table %s.%s error: %v", *tables[i].Schemaname, *tables[i].Tablename, err)
		}
	}
}

func GetConfigPath(configFile string) string {
	return path.Join(ProjectPath, "kafkaload/config", configFile)
}

func GetCoveragePath(configFile string) string {
	covPath := "/tmp/gpkafka_coverage"
	return path.Join(covPath, configFile)
}

func ConvertToCsvString(columns []string) string {
	buffer := bytes.Buffer{}
	w := csv.NewWriter(&buffer)
	w.Write(columns)
	w.Flush()
	return buffer.String()
}

func ParseHistoryRecord(line string) (*kafkaload.KafkaHistoryRecordV1, error) {
	//PartitionID, StartTime, EndTime, BeginOffset, EndOffset
	columns := strings.Split(line, "\t")
	record := &kafkaload.KafkaHistoryRecordV1{}
	var err error

	if len(columns) < 5 {
		gplog.Fatal(errors.Errorf("Invalid columns:%s", line), "")
	}
	gplog.Debug("partitionID is %v", columns[0])
	partitionID, err := strconv.Atoi(columns[0])
	record.PartitionID = int32(partitionID)
	gplog.FatalOnError(err, "PartitionID is invalid")
	record.StartTime, err = time.Parse(time.RFC3339, columns[1])
	gplog.FatalOnError(err, "StartTime is invalid")
	record.EndTime, err = time.Parse(time.RFC3339, columns[2])
	gplog.FatalOnError(err, "EndTime is invalid")
	record.BeginOffset, err = strconv.ParseInt(columns[3], 10, 64)
	gplog.FatalOnError(err, "BeginOffset is invalid")
	record.EndOffset, err = strconv.ParseInt(columns[4], 10, 64)
	gplog.FatalOnError(err, "EndOffset is invalid")

	return record, nil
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

func WaitForKafkaPartitionEOF(jobid string, partid int, offset int64) {
	conn, err := grpc.Dial(fmt.Sprintf("%s:5000", GpssHost), grpc.WithInsecure())
	if err != nil {
		Fail(err.Error())
	}
	cli := jobapi.NewJobServiceClient(conn)
	for {
		resp, err := cli.GetJobPartitionStatus(context.Background(), &jobapi.GetJobPartitionStatusRequest{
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

func WaitForJobStarted(jobid string) error {

	conn, err := grpc.Dial(fmt.Sprintf("%s:5000", GpssHost), grpc.WithInsecure())
	if err != nil {
		panic(err)
	}
	cli := jobapi.NewJobServiceClient(conn)
	for {
		resp, err := cli.ListJobs(context.Background(), &jobapi.ListJobRequest{
			ListAll: true,
		})
		if err != nil {
			return err
		}
		found := false
		for _, jobInfo := range resp.JobInfos {
			if jobid == jobInfo.Id {
				found = true
				break
			}
		}
		if found {
			resp, err := cli.GetJobStatus(context.Background(), &jobapi.GetJobStatusRequest{
				JobId: jobid,
			})
			if err != nil {
				return err
			}
			if resp.Status.Code != jobapi.JobStatusCode_JOB_STOPPED {
				return nil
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
	gplog.Debug(output)
	return output
}
