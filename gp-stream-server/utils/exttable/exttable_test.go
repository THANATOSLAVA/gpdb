package exttable_test

import (
	"fmt"
	"math"
	"net/url"
	"os/exec"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"

	"github.com/pivotal/gp-stream-server/services"
	. "github.com/pivotal/gp-stream-server/utils/db"
	. "github.com/pivotal/gp-stream-server/utils/exttable"

	gpss "github.com/pivotal/gp-stream-server"
)

func TestDBExtTable(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "GPDB external table Suite")
}

var _ = BeforeSuite(func() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameExttableTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
})

type TestExtTableInfo struct {
	UriLocation string
	FmtType     string
	FmtOpts     string
	Options     *string
	RejectLimit *int64
	Writable    bool
}

func getExternalTableInfo(tableName string, conn GPDBConnection) []TestExtTableInfo {
	results := []TestExtTableInfo{}
	sql := `SELECT
				x.urilocation, x.fmttype, x.fmtopts, x.options, x.rejectlimit, x.writable
			FROM pg_exttable x, pg_class c
			WHERE x.reloid=c.oid and c.relname=$1`
	if err := conn.Select(&results, sql, tableName); err != nil {
		Fail(fmt.Sprintf("Failed to get information of external table %s, %v", tableName, err))
	}

	return results
}

var _ = Describe("External table unit test suite", func() {
	Describe("Test CalculateTableNameHash", func() {
		var desc *GpfdistExtTableDesc
		BeforeEach(func() {
			desc = &GpfdistExtTableDesc{
				Address:      "gpfdist://127.0.0.1:8080/",
				SourceSchema: "public",
				SourceTable:  "test",
				Format:       "CSV",
			}
			err := desc.DecideDestSchemaAndTable("meta")
			Expect(err).To(Succeed())
		})
		It("Basic table", func() {
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("f628f55116140987adac30292944952e"))
		})
		It("Address change", func() {
			desc.Address = "gpfdist://127.0.0.1:8081/"
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("e788a87badd0ff34e7be33221d2d7c5f"))
		})
		It("SourceSchema change", func() {
			desc.SourceSchema = "testschema"
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("034e195fcbc96a9af289419dacf16abc"))
		})
		It("SourceTable change", func() {
			desc.SourceTable = "tbl"
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("84d32c2db0c1dfc5c44d700d32428d33"))
		})
		It("TableElementList change", func() {
			desc.TableElementList = "a int"
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("f3ff0f650e6f1536bc5570e7647b10c7"))
		})
		It("Format change", func() {
			desc.Format = "CUSTOM"
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("6835545f09f122c5e1178a16229ed9ed"))
		})
		It("Option change", func() {
			desc.Option = "formatter='protobuf_in'"
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("d6b83032ec3dc68053629b1a2e10bb8c"))
		})
		It("ErrorLimitCount change", func() {
			desc.ErrorLimitCount = 100
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("6fc55fabe5715e7beb6c4e180d011400"))
		})
		It("ErrorLimitPercentage change", func() {
			desc.ErrorLimitPercentage = 1
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("25554d433ca9972b6fe9359509c140df"))
		})
		It("Encrypted", func() {
			desc.Encrypted = true
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("e7fc140c4d813603d5ad3a4c21dfd42a"))
		})
		It("JobKey changed", func() {
			desc.JobKey = "JobName"
			hash := desc.CalculateTableNameHash()
			Expect(hash).To(Equal("cd21a25234184fb821361228d197423a"))
		})
	})
	Describe("Test GetErrorLogSQL", func() {
		exttable := "ext_test"
		standSQL := fmt.Sprintf(`SELECT cmdtime, errmsg, COALESCE(rawdata, encode(rawbytes, 'escape')) AS rawdata
		FROM gp_read_error_log('%s')`, exttable)
		standSQLPersitent := fmt.Sprintf(`SELECT cmdtime, errmsg, COALESCE(rawdata, encode(rawbytes, 'escape')) AS rawdata
		FROM gp_read_persistent_error_log('%s')`, exttable)
		It("Both startTime and endTime are empty", func() {
			sql := GetErrorLogSQL(exttable, "", "", false)
			result := standSQL
			Expect(sql).To(Equal(result))

			sql = GetErrorLogSQL(exttable, "", "", true)
			result = standSQLPersitent
			Expect(sql).To(Equal(result))
		})
		It("startTime is valid and endTime is empty", func() {
			sql := GetErrorLogSQL(exttable, "2019-08-30 09:36:27.042858+00", "", false)
			result := standSQL + " WHERE cmdtime >= '2019-08-30 09:36:27.042858+00'"
			Expect(sql).To(Equal(result))

			sql = GetErrorLogSQL(exttable, "2019-08-30 09:36:27.042858+00", "", true)
			result = standSQLPersitent + " WHERE cmdtime >= '2019-08-30 09:36:27.042858+00'"
			Expect(sql).To(Equal(result))
		})
		It("startTime is empty and endTime is valid", func() {
			sql := GetErrorLogSQL(exttable, "", "2019-08-30 10:36:27.042858+00", false)
			result := standSQL
			Expect(sql).To(Equal(result))

			sql = GetErrorLogSQL(exttable, "", "2019-08-30 10:36:27.042858+00", true)
			result = standSQLPersitent
			Expect(sql).To(Equal(result))
		})
		It("Both startTime and endTime are valid", func() {
			sql := GetErrorLogSQL(exttable, "2019-08-30 09:36:27.042858+00", "2019-08-30 10:36:27.042858+00", false)
			result := standSQL + " WHERE cmdtime >= '2019-08-30 09:36:27.042858+00' AND cmdtime <= '2019-08-30 10:36:27.042858+00'"
			Expect(sql).To(Equal(result))

			sql = GetErrorLogSQL(exttable, "2019-08-30 09:36:27.042858+00", "2019-08-30 10:36:27.042858+00", true)
			result = standSQLPersitent + " WHERE cmdtime >= '2019-08-30 09:36:27.042858+00' AND cmdtime <= '2019-08-30 10:36:27.042858+00'"
			Expect(sql).To(Equal(result))
		})
	})
})
var _ = Describe("External table test suite", func() {
	var (
		testconn GPDBConnection
	)
	BeforeEach(func() {
		var err error
		_ = exec.Command("dropdb", "testdb").Run()
		err = exec.Command("createdb", "testdb").Run()
		if err != nil {
			Fail(fmt.Sprintf("Could not create testdb: %v", err))
		}
		testconn, err = OpenDBConnFromEnv("testdb")
		if err != nil {
			Fail(fmt.Sprintf("Could not connect to testdb: %v", err))
		}
	})
	AfterEach(func() {
		testconn.Close()
		err := exec.Command("dropdb", "testdb").Run()
		if err != nil {
			fmt.Printf("Could not drop testdb: %v\n", err)
		}
	})

	Describe("Test createExtTable", func() {
		BeforeEach(func() {
			err := exec.Command("psql", "testdb", "-c", "CREATE TABLE test_tbl_exttbl(a int)").Run()
			if err != nil {
				Fail(fmt.Sprintf("Could not create table \"test_tbl_exttbl\": %v", err))
			}
			err = exec.Command("psql", "testdb", "-c", "CREATE SCHEMA staging").Run()
			if err != nil {
				Fail(fmt.Sprintf("Could not create schema \"staging\": %v\n", err))
			}
		})
		AfterEach(func() {
			err := exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_tbl_exttbl").Run()
			if err != nil {
				Fail(fmt.Sprintf("Could not drop table \"test_tbl_exttbl\": %v\n", err))
			}
			err = exec.Command("psql", "testdb", "-c", "DROP SCHEMA IF EXISTS staging CASCADE").Run()
			if err != nil {
				Fail(fmt.Sprintf("Could not drop schema \"staging\": %v\n", err))
			}
		})

		It("CreateExtTable should create table with exact columns if TableElementList is provided", func() {
			extTableDesc := &GpfdistExtTableDesc{
				SourceSchema:         "public",
				SourceTable:          "test_tbl_exttbl",
				DestSchema:           "",
				DestTable:            "",
				TableElementList:     "a int, b text, c varchar(10), d numeric(5,3)",
				Encrypted:            false,
				Option:               "formatter=protobuf_in",
				Format:               "CUSTOM",
				Address:              "127.0.0.1:8080",
				AppPrefix:            "gpkafkaload",
				ErrorLimitCount:      10,
				ErrorLimitPercentage: 0,
			}

			Expect(extTableDesc.DecideDestSchemaAndTable("staging")).To(BeNil())
			Expect(extTableDesc.DestSchema).To(Equal("staging"))
			Expect(strings.Contains(extTableDesc.DestTable, extTableDesc.AppPrefix)).To(BeTrue())

			// External table doesn't exist
			exists, err := testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeFalse())

			// Create external table
			_, err = CreateExtTable(extTableDesc, testconn, false)
			Expect(err).To(BeNil())

			// External table has been created
			exists, err = testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeTrue())

			columns, err := testconn.DescribeTable(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())

			type ColumnAnswer struct {
				Name             string
				DatabaseTypeName string
				Length           int64
				Precision        int64
				Scale            int64
			}

			answers := []ColumnAnswer{
				ColumnAnswer{Name: "a", DatabaseTypeName: "INT4"},
				ColumnAnswer{Name: "b", DatabaseTypeName: "TEXT", Length: math.MaxInt64},
				ColumnAnswer{Name: "c", DatabaseTypeName: "VARCHAR", Length: 10},
				ColumnAnswer{Name: "d", DatabaseTypeName: "NUMERIC", Precision: 5, Scale: 3},
			}

			Expect(len(columns)).To(Equal(len(answers)))
			for i := range answers {
				Expect(columns[i].Name()).To(Equal(answers[i].Name))
				Expect(columns[i].DatabaseTypeName()).To(Equal(answers[i].DatabaseTypeName))
				length, _ := columns[i].Length()
				Expect(length).To(Equal(answers[i].Length))
				precision, scale, _ := columns[i].DecimalSize()
				Expect(precision).To(Equal(answers[i].Precision))
				Expect(scale).To(Equal(answers[i].Scale))
			}
		})
		It("CreateExtTable should succeed if the external table does not exist", func() {
			extTableDesc := &GpfdistExtTableDesc{
				SourceSchema:         "public",
				SourceTable:          "test_tbl_exttbl",
				DestSchema:           "",
				DestTable:            "",
				Encrypted:            false,
				Option:               "formatter=protobuf_in",
				Format:               "CUSTOM",
				Address:              "127.0.0.1:8080",
				AppPrefix:            "gpkafkaload",
				ErrorLimitCount:      10,
				ErrorLimitPercentage: 0,
			}
			Expect(extTableDesc.DecideDestSchemaAndTable("staging")).To(BeNil())
			Expect(extTableDesc.DestSchema).To(Equal("staging"))
			Expect(strings.Contains(extTableDesc.DestTable, extTableDesc.AppPrefix)).To(BeTrue())

			// External table doesn't exist
			exists, err := testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeFalse())

			// Create external table
			extTable, err := CreateExtTable(extTableDesc, testconn, false)
			Expect(err).To(BeNil())

			// External table has been created
			exists, err = testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeTrue())

			// Check the details of the external table
			location := fmt.Sprintf("{gpfdist://%s/%s/%s}", extTableDesc.Address, extTableDesc.AppPrefix, url.QueryEscape(extTable.QuotedTableName))
			customFormat := "b"
			formatter := "protobuf_in"

			results := getExternalTableInfo(extTableDesc.DestTable, testconn)
			Expect(len(results)).To(Equal(1))
			Expect(results[0].UriLocation).To(Equal(location))
			Expect(results[0].FmtType).To(Equal(customFormat))
			Expect(strings.Contains(results[0].FmtOpts, formatter)).To(BeTrue())
			Expect(*results[0].RejectLimit).To(Equal(extTableDesc.ErrorLimitCount))
			Expect(results[0].Writable).To(BeFalse())
		})

		It("CreateExtTable should create an external table of 'gpfdists' if encrypted is true ", func() {
			extTableDesc := &GpfdistExtTableDesc{
				SourceSchema:         "public",
				SourceTable:          "test_tbl_exttbl",
				DestSchema:           "public",
				DestTable:            "aaa",
				Encrypted:            true,
				Option:               "",
				Format:               "CSV",
				Address:              "localhost:8080",
				AppPrefix:            "gpss",
				ErrorLimitCount:      0,
				ErrorLimitPercentage: 50,
			}

			//DestTable and DestSchema will be overridded
			Expect(extTableDesc.DecideDestSchemaAndTable("staging")).To(BeNil())
			Expect(extTableDesc.DestSchema).To(Equal("staging"))
			Expect(strings.Contains(extTableDesc.DestTable, extTableDesc.AppPrefix)).To(BeTrue())

			// External table doesn't exist
			exists, err := testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeFalse())

			// Create external table
			extTable, err := CreateExtTable(extTableDesc, testconn, false)
			Expect(err).To(BeNil())

			// External table has been created
			exists, err = testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeTrue())

			// Check the details of the external table
			location := fmt.Sprintf("{gpfdists://%s/%s/%s}", extTableDesc.Address, extTableDesc.AppPrefix, url.QueryEscape(extTable.QuotedTableName))
			customFormat := "c"
			formatter := ""

			results := getExternalTableInfo(extTableDesc.DestTable, testconn)
			Expect(len(results)).To(Equal(1))
			Expect(results[0].UriLocation).To(Equal(location))
			Expect(results[0].FmtType).To(Equal(customFormat))
			Expect(strings.Contains(results[0].FmtOpts, formatter)).To(BeTrue())
			Expect(int32(*results[0].RejectLimit)).To(Equal(extTableDesc.ErrorLimitPercentage))
			Expect(results[0].Writable).To(BeFalse())
		})

		It("CreateExtTable should succeed if the external table already exist", func() {
			extTableDesc := &GpfdistExtTableDesc{
				SourceSchema:         "public",
				SourceTable:          "test_tbl_exttbl",
				DestSchema:           "",
				DestTable:            "",
				Option:               "formatter=protobuf_in",
				Format:               "CUSTOM",
				Address:              "localhost",
				AppPrefix:            "gpkafkaload",
				ErrorLimitCount:      10,
				ErrorLimitPercentage: 0,
			}
			Expect(extTableDesc.DecideDestSchemaAndTable("staging")).To(BeNil())
			Expect(extTableDesc.DestSchema).To(Equal("staging"))
			Expect(strings.Contains(extTableDesc.DestTable, extTableDesc.AppPrefix)).To(BeTrue())

			// Create an external table has the same name as the target external table
			createTableSql := fmt.Sprintf(`
CREATE EXTERNAL TABLE %s.%s
(id int, name text)
LOCATION ( 'gpfdist://filehost:8081/*.csv' )
FORMAT 'CSV' ( DELIMITER ',' )`,
				extTableDesc.DestSchema, extTableDesc.DestTable)
			err := exec.Command("psql", "testdb", "-c", createTableSql).Run()
			if err != nil {
				Fail(fmt.Sprintf("Could not create table \"%s.%s\": %v",
					extTableDesc.DestSchema, extTableDesc.DestTable, err))
			}

			// Create external table
			extTable, err := CreateExtTable(extTableDesc, testconn, false)
			Expect(err).To(BeNil())
			Expect(strings.Contains(extTable.QuotedTableName, extTableDesc.AppPrefix)).To(BeTrue())

			// CreateExtTable didn't create a new external table as there's one exists.
			results := getExternalTableInfo(extTableDesc.DestTable, testconn)
			Expect(len(results)).To(Equal(1))
			// Since it is not newly created, the error log was not enabled.
			Expect(results[0].RejectLimit).To(BeNil())
		})
	})

})
