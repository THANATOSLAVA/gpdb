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

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/greenplum-db/gpss/utils/db"
	. "github.com/greenplum-db/gpss/utils/exttable"
)

func TestDBExtTable(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "GPDB external table Suite")
}

type ExtTableInfo struct {
	UriLocation string
	FmtType     string
	FmtOpts     string
	Options     string
	RejectLimit int64
	Writable    bool
}

func getExternalTableInfo(tableName string, conn GPDBConnection) []ExtTableInfo {
	results := []ExtTableInfo{}
	sql := `SELECT
				x.urilocation, x.fmttype, x.fmtopts, x.options, x.rejectlimit, x.writable 
			FROM pg_exttable x, pg_class c 
			WHERE x.reloid=c.oid and c.relname=$1`
	if err := conn.Connection().SelectWithArgs(&results, sql, tableName); err != nil {
		Fail(fmt.Sprintf("Failed to get information of external table %s", tableName))
	}

	return results
}

var _ = Describe("External table test suite", func() {
	var (
		testconn GPDBConnection
	)
	BeforeEach(func() {
		var err error
		testhelper.SetupTestLogger()
		exec.Command("dropdb", "testdb").Run()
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

			extTableDesc.DecideDestSchemaAndTable("staging")
			Expect(extTableDesc.DestSchema).To(Equal("staging"))
			Expect(strings.Contains(extTableDesc.DestTable, extTableDesc.AppPrefix)).To(BeTrue())

			// External table doesn't exist
			exists, err := testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeFalse())

			// Create external table
			CreateExtTable(extTableDesc, testconn)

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
			for i, _ := range answers {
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
			extTableDesc.DecideDestSchemaAndTable("staging")
			Expect(extTableDesc.DestSchema).To(Equal("staging"))
			Expect(strings.Contains(extTableDesc.DestTable, extTableDesc.AppPrefix)).To(BeTrue())

			// External table doesn't exist
			exists, err := testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeFalse())

			// Create external table
			extSchemaTableName := CreateExtTable(extTableDesc, testconn)

			// External table has been created
			exists, err = testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeTrue())

			// Check the details of the external table
			location := fmt.Sprintf("{gpfdist://%s/%s/%s}", extTableDesc.Address, extTableDesc.AppPrefix, url.QueryEscape(extSchemaTableName))
			customFormat := "b"
			formatter := "protobuf_in"

			results := getExternalTableInfo(extTableDesc.DestTable, testconn)
			Expect(len(results)).To(Equal(1))
			Expect(results[0].UriLocation).To(Equal(location))
			Expect(results[0].FmtType).To(Equal(customFormat))
			Expect(strings.Contains(results[0].FmtOpts, formatter)).To(BeTrue())
			Expect(results[0].RejectLimit).To(Equal(extTableDesc.ErrorLimitCount))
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
			extTableDesc.DecideDestSchemaAndTable("staging")
			Expect(extTableDesc.DestSchema).To(Equal("staging"))
			Expect(strings.Contains(extTableDesc.DestTable, extTableDesc.AppPrefix)).To(BeTrue())

			// External table doesn't exist
			exists, err := testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeFalse())

			// Create external table
			extSchemaTableName := CreateExtTable(extTableDesc, testconn)

			// External table has been created
			exists, err = testconn.CheckTableExist(extTableDesc.DestSchema, extTableDesc.DestTable)
			Expect(err).To(BeNil())
			Expect(exists).To(BeTrue())

			// Check the details of the external table
			location := fmt.Sprintf("{gpfdists://%s/%s/%s}", extTableDesc.Address, extTableDesc.AppPrefix, url.QueryEscape(extSchemaTableName))
			customFormat := "c"
			formatter := ""

			results := getExternalTableInfo(extTableDesc.DestTable, testconn)
			Expect(len(results)).To(Equal(1))
			Expect(results[0].UriLocation).To(Equal(location))
			Expect(results[0].FmtType).To(Equal(customFormat))
			Expect(strings.Contains(results[0].FmtOpts, formatter)).To(BeTrue())
			Expect(int32(results[0].RejectLimit)).To(Equal(extTableDesc.ErrorLimitPercentage))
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
			extTableDesc.DecideDestSchemaAndTable("staging")
			Expect(extTableDesc.DestSchema).To(Equal("staging"))
			Expect(strings.Contains(extTableDesc.DestTable, extTableDesc.AppPrefix)).To(BeTrue())

			// Create a table has the same name as the target external table
			createTableSql := fmt.Sprintf("CREATE TABLE %s.%s(c1 int)",
				extTableDesc.DestSchema, extTableDesc.DestTable)
			err := exec.Command("psql", "testdb", "-c", createTableSql).Run()
			if err != nil {
				Fail(fmt.Sprintf("Could not create table \"%s.%s\": %v",
					extTableDesc.DestSchema, extTableDesc.DestTable, err))
			}

			// Create external table
			extSchemaTableName := CreateExtTable(extTableDesc, testconn)
			Expect(strings.Contains(extSchemaTableName, extTableDesc.AppPrefix)).To(BeTrue())

			// CreateExtTable didn't create the external table as there's a heap table of the
			// same name.
			results := getExternalTableInfo(extTableDesc.DestTable, testconn)
			Expect(len(results)).To(Equal(0))
		})
	})

})
