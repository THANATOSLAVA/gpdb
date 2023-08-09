package db_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/onsi/ginkgo/extensions/table"
	mock "github.com/pivotal/gp-stream-server/mocks"

	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"

	"github.com/blang/semver"

	"github.com/pivotal/gp-stream-server/utils/testhelper"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

const (
	descriptionDBCloseFailed = "db close failed, reason: %v\n"
)

var testReporter *testing.T

func TestDBOperation(t *testing.T) {
	testReporter = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "GPDB operation  Suite")
}

var _ = BeforeSuite(func() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameDBOperationTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
})

func getKerberosConn(kerberosUser string, dbConn db.GPDBConnection, dbName string, pghost string) (db.GPDBConnection, error) {
	pgport := 15432
	testhelper.AssertQueryRuns(dbConn, fmt.Sprintf("DROP ROLE IF EXISTS \"%s\"", kerberosUser))
	testhelper.AssertQueryRuns(dbConn, fmt.Sprintf("CREATE ROLE \"%s\" SUPERUSER LOGIN", kerberosUser))
	dsn := db.NewDataSourceName(dbName, kerberosUser, "", pghost, pgport)
	keberoseConn, err := db.OpenDBConn(context.Background(), dsn)
	return keberoseConn, err
}

func printDBCloseFailedErr(err error) {
	if nil != err {
		fmt.Printf(descriptionDBCloseFailed, err)
	}
}

var _ = Describe("libpq test suite", func() {
	It("setup", func() {
		var err error
		_ = exec.Command("dropdb", "testdb").Run()
		err = exec.Command("createdb", "testdb").Run()
		if err != nil {
			Fail(fmt.Sprintf("Could not create testdb: %v", err))
		}
		conn, err := db.OpenDBConnFromEnv("testdb")
		if err != nil {
			Fail(fmt.Sprintf("Could not open testdb: %v", err))
		}
		defer conn.Close()
		_, err = conn.Exec("DROP ROLE IF EXISTS \"ssltestuser\"")
		if err != nil {
			Fail(fmt.Sprintf("Could not drop role: %v", err))
		}
		_, err = conn.Exec("CREATE ROLE \"ssltestuser\" SUPERUSER LOGIN")
		if err != nil {
			Fail(fmt.Sprintf("Could not create role: %v", err))
		}
		_, err = conn.Exec("DROP ROLE IF EXISTS \"testnossl\"")
		if err != nil {
			Fail(fmt.Sprintf("Could not drop role: %v", err))
		}
		_, err = conn.Exec("CREATE ROLE \"testnossl\" SUPERUSER LOGIN")
		if err != nil {
			Fail(fmt.Sprintf("Could not create role: %v", err))
		}
	})
	It("Default connection use SSL", func() {
		dsn := db.NewDataSourceName("testdb", "gpadmin", "", "", 0)
		conn, err := dsn.Open()
		Expect(err).To(BeNil())
		defer conn.Close()
		var ssl []string
		err = conn.Select(&ssl, "show ssl")
		Expect(err).To(BeNil())
		Expect(len(ssl)).To(Equal(1))
		Expect(ssl[0]).To(Equal("on"))
	})

	It("Connection without SSL", func() {
		dsn := db.NewDataSourceName("testdb", "gpadmin", "", "", 0)
		dsn.DisableSSL()
		conn, err := dsn.Open()
		Expect(err).To(BeNil())
		defer conn.Close()
		var ssl []string
		err = conn.Select(&ssl, "show ssl")
		Expect(err).To(BeNil())
		Expect(len(ssl)).To(Equal(1))
		// This only shows that ssl is enabled on the server side.
		// But there's no easy way to check connection is plaintext on gpdb5(pg8.3)
		Expect(ssl[0]).To(Equal("on"))
	})
	It("Connection with hostnossl set in pg_hba.conf", func() {
		conn, err := db.OpenDBConnForDataAPI(context.Background(), db.NewDataSourceName("testdb", "testnossl", "password", "localhost", 15432))
		Expect(err).To(BeNil())
		defer conn.Close()
		var ssl []string
		err = conn.Select(&ssl, "show ssl")
		Expect(err).To(BeNil())
		Expect(len(ssl)).To(Equal(1))
		Expect(ssl[0]).To(Equal("on"))
	})

	It("Connect to gpdb with wrong host to test timeout", func() {
		_, err := db.OpenDBConnForDataAPI(context.Background(), db.NewDataSourceName("testdb", "testnossl", "passowrd", "1.1.1.1", 15432))
		Expect(err.Error()).To(ContainSubstring("failed to connect to gpdb: timeout, host:1.1.1.1 port:15432"))
	})

	// Requires gpdb with SSL on and ssl_ca_file configured.
	// ssltestuser must be configured to use hostssl and cert in pg_hba.conf.
	// postgresql.crt, postgresql.key, root.crt must present at ~/.postgresql/
	It("Connection with SSL mutual authentication", func() {
		dsn := db.NewDataSourceName("testdb", "ssltestuser", "", "", 0)
		dsn.EnableFullSSL()
		conn, err := dsn.Open()
		Expect(err).To(BeNil())
		defer conn.Close()
		var ssl []string
		err = conn.Select(&ssl, "show ssl")
		Expect(err).To(BeNil())
		Expect(len(ssl)).To(Equal(1))
		Expect(ssl[0]).To(Equal("on"))
	})
})

var _ = Describe("GPDB operation test suite", func() {
	var (
		testconn db.GPDBConnection
	)
	BeforeEach(func() {
		var err error
		_ = exec.Command("dropdb", "testdb").Run()
		output, err := exec.Command("createdb", "testdb").CombinedOutput()
		if err != nil {
			Fail(fmt.Sprintf("Could not create testdb: %v, %s", err, string(output)))
		}
		testconn, err = db.OpenDBConnFromEnv("testdb")
		if err != nil {
			Fail(fmt.Sprintf("Could not connect to testdb: %v", err))
		}
	})
	AfterEach(func() {
		printDBCloseFailedErr(testconn.Close())
		err := exec.Command("dropdb", "testdb").Run()
		if err != nil {
			fmt.Printf("Could not drop testdb: %v\n", err)
		}
	})

	Describe("GPDBConnection test suite", func() {
		Context("Succeed", func() {
			It("ORCA is enabled", func() {
				var result []string
				err := testconn.Select(&result, "show optimizer")
				Expect(err).To(BeNil())
				Expect(len(result)).To(Equal(1))
				Expect(result[0]).To(Equal("on"))
			})

			It("GetDB", func() {
				db.MaxClockDiff = 0
				defer func() {
					db.MaxClockDiff = time.Minute * 5
				}()
				conn, err := db.OpenDBConnFromEnv("testdb")

				Expect(conn).To(BeNil())
				Expect(err).To(Equal(db.ErrClockDiffLimitExceeded))
			})

			It("CheckTableExist for table doesn't exist", func() {
				cmd := exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_tbl")
				err := cmd.Run()
				Expect(err).Should(BeNil())
				exists, err := testconn.CheckTableExist("public", "test_tbl")
				Expect(exists).Should(BeFalse())
				Expect(err).Should(BeNil())
			})

			It("CheckTableExist for table exists", func() {
				cmd := exec.Command("psql", "testdb", "-c", "create table test_tbl(a int)")
				err := cmd.Run()
				Expect(err).Should(BeNil())
				exists, _ := testconn.CheckTableExist("public", "test_tbl")
				Expect(exists).Should(BeTrue())
			})

			It("CheckUniqueKey for heap with/without unique key", func() {
				cmd := exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_w_uk")
				err := cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_w_uk(id INT unique, name TEXT)")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_wo_uk")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_wo_uk(id INT, name TEXT)")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				result, err := testconn.CheckUniqueKey("public", "test_w_uk", "id")
				Expect(err).Should(BeNil())
				Expect(result).To(BeTrue())
				result, err = testconn.CheckUniqueKey("public", "test_w_uk", "name")
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
				result, err = testconn.CheckUniqueKey("public", "test_wo_uk", "id")
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
				result, err = testconn.CheckUniqueKey("public", "test_wo_uk", "name")
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
			})

			It("CheckPrimaryKey for heap with/without primary key", func() {
				cmd := exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_w_pk")
				err := cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_w_pk(id INT primary key, name TEXT)")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_wo_pk")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_wo_pk(id INT, name TEXT)")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				result, err := testconn.CheckPrimaryKey("public", "test_w_pk", "id")
				Expect(err).Should(BeNil())
				Expect(result).To(BeTrue())
				result, err = testconn.CheckPrimaryKey("public", "test_w_pk", "name")
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
				result, err = testconn.CheckPrimaryKey("public", "test_wo_pk", "id")
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
				result, err = testconn.CheckPrimaryKey("public", "test_wo_pk", "name")
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
			})

			It("CheckCombineUniqueKeys for heap with/without combined unique key", func() {
				version, err := testconn.GetGPDBVersion()
				Expect(err).To(BeNil())
				if version.Major < 6 {
					Skip(fmt.Sprintf("Skip CheckCombineUniqueKeys() tests for GPDB %v", version))
				}

				cmd := exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_with_combine_1uk")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_with_combine_1uk(i int, j int, unique(i))")
				err = cmd.Run()
				Expect(err).Should(BeNil())

				var case1 = []string{}
				var case2 = []string{"i"}
				var case3 = []string{"i", "j"}

				result, err := testconn.CheckCombineUniqueKeys("public", "test_with_combine_1uk", case1)
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
				result, err = testconn.CheckCombineUniqueKeys("public", "test_with_combine_1uk", case2)
				Expect(err).Should(BeNil())
				Expect(result).To(BeTrue())
				result, err = testconn.CheckCombineUniqueKeys("public", "test_with_combine_1uk", case3)
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())

				cmd = exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_with_combine_2uk")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_with_combine_2uk(i int, j int, k int, unique(i, j))")
				err = cmd.Run()
				Expect(err).Should(BeNil())

				var case4 = []string{"i", "j"}
				var case5 = []string{"i", "k"}
				var case6 = []string{"j", "k"}

				result, err = testconn.CheckCombineUniqueKeys("public", "test_with_combine_2uk", case4)
				Expect(err).Should(BeNil())
				Expect(result).To(BeTrue())
				result, err = testconn.CheckCombineUniqueKeys("public", "test_with_combine_2uk", case5)
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
				result, err = testconn.CheckCombineUniqueKeys("public", "test_with_combine_2uk", case6)
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
			})

			It("CheckCombinePrimaryKeys for heap with/without combined primary key", func() {
				version, err := testconn.GetGPDBVersion()
				Expect(err).To(BeNil())
				if version.Major < 6 {
					Skip(fmt.Sprintf("Skip CheckCombinePrimaryKeys() tests for GPDB %v", version))
				}

				cmd := exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_with_combine_1pk")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_with_combine_1pk(i int, j int, primary key(i))")
				err = cmd.Run()
				Expect(err).Should(BeNil())

				var case1 = []string{}
				var case2 = []string{"i"}
				var case3 = []string{"i", "j"}

				result, err := testconn.CheckCombinePrimaryKeys("public", "test_with_combine_1pk", case1)
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
				result, err = testconn.CheckCombinePrimaryKeys("public", "test_with_combine_1pk", case2)
				Expect(err).Should(BeNil())
				Expect(result).To(BeTrue())
				result, err = testconn.CheckCombinePrimaryKeys("public", "test_with_combine_1pk", case3)
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())

				cmd = exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_with_combine_2pk")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_with_combine_2pk(i int, j int, k int, primary key(i, j))")
				err = cmd.Run()
				Expect(err).Should(BeNil())

				var case4 = []string{"i", "j"}
				var case5 = []string{"i", "k"}
				var case6 = []string{"j", "k"}

				result, err = testconn.CheckCombinePrimaryKeys("public", "test_with_combine_2pk", case4)
				Expect(err).Should(BeNil())
				Expect(result).To(BeTrue())
				result, err = testconn.CheckCombinePrimaryKeys("public", "test_with_combine_2pk", case5)
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
				result, err = testconn.CheckCombinePrimaryKeys("public", "test_with_combine_2pk", case6)
				Expect(err).Should(BeNil())
				Expect(result).NotTo(BeTrue())
			})

			It("GetTableStorage for heap, ao and aoco", func() {
				version, err := testconn.GetGPDBVersion()
				Expect(err).To(BeNil())
				if version.Major < 6 {
					Skip(fmt.Sprintf("Skip GetTableStorage() tests for GPDB %v", version))
				}

				cmd := exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_heap")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_ao")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_aoco")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_ext")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_part")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_heap(id INT, name TEXT)")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_ao(id INT, name TEXT) WITH (appendonly=true)")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE TABLE test_aoco(id INT, name TEXT) WITH (appendonly=true, orientation=column)")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "CREATE EXTERNAL TABLE test_ext(id INT, name TEXT) location ('file://127.0.0.1/a.csv') format 'csv' (delimiter ' ');")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				sql := `CREATE TABLE test_part
(uid int, fdate character varying(32))
PARTITION BY RANGE(fdate) 
(PARTITION p1 START ('2023-01-01') INCLUSIVE END ('2023-06-30') EXCLUSIVE, 
PARTITION p2 START ('2023-07-01') INCLUSIVE END ('2023-12-31') EXCLUSIVE, 
DEFAULT PARTITION pdefault);`
				cmd = exec.Command("psql", "testdb", "-c", sql)
				err = cmd.Run()
				Expect(err).Should(BeNil())
				storageType, err := testconn.GetTableStorage("public", "test_heap")
				Expect(err).Should(BeNil())
				Expect(storageType).To(Equal(db.StorageHeap))
				storageType, err = testconn.GetTableStorage("public", "test_ao")
				Expect(storageType).To(Equal(db.StorageAO))
				Expect(err).Should(BeNil())
				storageType, err = testconn.GetTableStorage("public", "test_aoco")
				Expect(storageType).To(Equal(db.StorageAOCO))
				Expect(err).Should(BeNil())
				storageType, err = testconn.GetTableStorage("public", "test_ext")
				Expect(storageType).To(Equal(db.StorageForeign))
				Expect(err).Should(BeNil())
				storageType, err = testconn.GetTableStorage("public", "test_part")
				Expect(storageType).To(Equal(db.StoragePartitioned))
				Expect(err).Should(BeNil())
			})

			It("DescribeTable returns columns and types", func() {
				type ColumnTypeAnswer struct {
					Name             string
					DatabaseTypeName string
					Length           int64
					LengthOk         bool
					Precision        int64
					Scale            int64
					DecimalOk        bool
					Nullable         bool
					NullableOk       bool
				}

				cmd := exec.Command("psql", "testdb", "-c", `create table test_tbl_desc(c1 text,
					 c2 bytea, c3 varchar(55), c4 char(66), c5 varbit(77),
					  c6 bit(88), c7 numeric(5,3), c8 int not null, c9 varchar, c10 varbit);`)
				err := cmd.Run()
				Expect(err).Should(BeNil())

				answer := []ColumnTypeAnswer{
					{Name: "c1", DatabaseTypeName: "TEXT", Length: math.MaxInt64, LengthOk: true, Precision: 0, Scale: 0, DecimalOk: false, Nullable: true, NullableOk: true},
					{Name: "c2", DatabaseTypeName: "BYTEA", Length: math.MaxInt64, LengthOk: true, Precision: 0, Scale: 0, DecimalOk: false, Nullable: true, NullableOk: true},
					{Name: "c3", DatabaseTypeName: "VARCHAR", Length: 55, LengthOk: true, Precision: 0, Scale: 0, DecimalOk: false, Nullable: true, NullableOk: true},
					{Name: "c4", DatabaseTypeName: "BPCHAR", Length: 66, LengthOk: true, Precision: 0, Scale: 0, DecimalOk: false, Nullable: true, NullableOk: true},
					{Name: "c5", DatabaseTypeName: "VARBIT", Length: 77, LengthOk: true, Precision: 0, Scale: 0, DecimalOk: false, Nullable: true, NullableOk: true},
					{Name: "c6", DatabaseTypeName: "BIT", Length: 88, LengthOk: true, Precision: 0, Scale: 0, DecimalOk: false, Nullable: true, NullableOk: true},
					{Name: "c7", DatabaseTypeName: "NUMERIC", Length: 0, LengthOk: false, Precision: 5, Scale: 3, DecimalOk: true, Nullable: true, NullableOk: true},
					{Name: "c8", DatabaseTypeName: "INT4", Length: 0, LengthOk: false, Precision: 0, Scale: 0, DecimalOk: false, Nullable: false, NullableOk: true},
					{Name: "c9", DatabaseTypeName: "VARCHAR", Length: math.MaxInt64, LengthOk: true, Precision: 0, Scale: 0, DecimalOk: false, Nullable: true, NullableOk: true},
					{Name: "c10", DatabaseTypeName: "VARBIT", Length: math.MaxInt64, LengthOk: true, Precision: 0, Scale: 0, DecimalOk: false, Nullable: true, NullableOk: true},
				}

				columns, err := testconn.DescribeTable("public", "test_tbl_desc")
				Expect(err).Should(BeNil())
				Expect(len(columns)).Should(Equal(len(answer)))
				for i := range answer {
					Expect(columns[i].Name()).Should(Equal(answer[i].Name))
					Expect(columns[i].DatabaseTypeName()).Should(Equal(strings.ToUpper(answer[i].DatabaseTypeName)))
					length, ok := columns[i].Length()
					Expect(length).Should(Equal(answer[i].Length))
					Expect(ok).Should(Equal(answer[i].LengthOk))
					precision, scale, ok := columns[i].DecimalSize()
					Expect(precision).Should(Equal(answer[i].Precision))
					Expect(scale).Should(Equal(answer[i].Scale))
					Expect(ok).Should(Equal(answer[i].DecimalOk))
					nullable, ok := columns[i].Nullable()
					Expect(nullable).Should(Equal(answer[i].Nullable))
					Expect(ok).Should(Equal(answer[i].NullableOk))
				}
			})

			It(`List all tables of one specific schema, will include all heap/ao/aocs tables,
				won't include view/index/sequence`, func() {
				cmd := exec.Command("psql", "testdb", "-c", "create schema testschema")
				err := cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "create table testschema.t(c1 int)")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "create table testschema.ao(c1 int) with (appendonly=true)")
				err = cmd.Run()
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "create view testschema.v as select * from testschema.t")
				err = cmd.Run()
				Expect(err).Should(BeNil())

				tables, err := testconn.ListTable("testschema")
				Expect(err).Should(BeNil())
				Expect(len(tables)).Should(Equal(2))
				Expect(tables[0].Name).Should(Equal("t"))
				Expect(tables[0].Type).Should(Equal("table"))
				Expect(tables[1].Name).Should(Equal("ao"))
				Expect(tables[1].Type).Should(Equal("table"))

				cmd = exec.Command("psql", "testdb", "-c", "drop schema testschema cascade")
				err = cmd.Run()
				Expect(err).Should(BeNil())
			})

			It("List all schemas, exclude 'pg_xxx', 'gp_xxx' and 'information_schema'", func() {
				cmd := exec.Command("psql", "testdb", "-c", "create schema testschema")
				err := cmd.Run()
				Expect(err).Should(BeNil())

				schemas, err := testconn.ListSchema()
				Expect(err).Should(BeNil())
				Expect(len(schemas)).Should(Equal(2))
				Expect(schemas[0].Name).Should(Equal("public"))
				Expect(schemas[0].Owner).Should(Equal("gpadmin"))
				Expect(schemas[1].Name).Should(Equal("testschema"))
				Expect(schemas[1].Owner).Should(Equal("gpadmin"))

				cmd = exec.Command("psql", "testdb", "-c", "drop schema testschema")
				err = cmd.Run()
				Expect(err).Should(BeNil())
			})

			It("Create table base on db.ColumnDesc and DescribeTable returns columns and types", func() {
				type columnTypeAnswer struct {
					Name             string
					DatabaseTypeName string
				}

				var testTable = [...]db.ColumnDesc{
					{"c1", "timestamp", false},
					{"c2", "int8", false},
					{"c3", "int4", false},
					{"c4", "text", false},
				}

				_, err := testconn.CreateTable("test_tbl", testTable[0:])
				Expect(err).Should(BeNil())

				answer := []columnTypeAnswer{
					{Name: "c1", DatabaseTypeName: "TIMESTAMP"},
					{Name: "c2", DatabaseTypeName: "INT8"},
					{Name: "c3", DatabaseTypeName: "INT4"},
					{Name: "c4", DatabaseTypeName: "TEXT"},
				}

				columns, err := testconn.DescribeTable("public", "test_tbl")
				Expect(err).Should(BeNil())
				Expect(len(columns)).Should(Equal(len(answer)))
				for i := range answer {
					Expect(columns[i].Name()).Should(Equal(answer[i].Name))
					Expect(columns[i].DatabaseTypeName()).Should(Equal(strings.ToUpper(answer[i].DatabaseTypeName)))
				}
			})
			It("Create table base on db.ColumnDesc with distributed column", func() {
				var testTable = [...]db.ColumnDesc{
					{"c1", "timestamp", false},
					{"c2", "int8", true},
					{"c3", "int4", true},
					{"c4", "text", false},
				}

				_, err := testconn.CreateTable("test_tbl", testTable[0:])
				Expect(err).Should(BeNil())

				cmd := exec.Command("psql", "testdb", "-c", "\\d test_tbl")
				output, err := cmd.CombinedOutput()
				Expect(err).Should(BeNil())
				Expect(strings.Contains(string(output), "Distributed by: (c2, c3)")).To(BeTrue())
			})
			It("Create gpss extension if not exist", func() {
				cmd := exec.Command("psql", "testdb", "-c", "drop extension if exists gpss")
				err := cmd.Run()
				Expect(err).Should(BeNil())
				err = testconn.CreateExtension("gpss")
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "\\dx gpss")
				output, err := cmd.CombinedOutput()
				Expect(err).Should(BeNil())
				Expect(string(output)).To(ContainSubstring("Extension which implements kinds of gpss formaters and protocol buffer"))
			})
			It("Create gpss extension has no error if exists", func() {
				cmd := exec.Command("psql", "testdb", "-c", "create extension if not exists gpss")
				err := cmd.Run()
				Expect(err).Should(BeNil())
				//Make sure gpss extension has been created
				cmd = exec.Command("psql", "testdb", "-c", "\\dx gpss")
				output, err := cmd.CombinedOutput()
				Expect(err).Should(BeNil())
				Expect(string(output)).To(ContainSubstring("Extension which implements kinds of gpss formaters and protocol buffer"))
				err = testconn.CreateExtension("gpss")
				Expect(err).Should(BeNil())
			})
			It("Create invalid extension, return error", func() {
				err := testconn.CreateExtension("invalid")
				Expect(err).ShouldNot(BeNil())
				Expect(err.Error()).To(ContainSubstring("could not open extension control file"))
			})
			It("Create empty extension, return error", func() {
				err := testconn.CreateExtension("")
				Expect(err).ShouldNot(BeNil())
				Expect(err.Error()).To(ContainSubstring(db.ExtensionNameRequired))
			})

			It("Rename table test, public schema", func() {
				cmd := exec.Command("psql", "testdb", "-c", "CREATE TABLE oldtable(a int)")
				_, err := cmd.CombinedOutput()
				Expect(err).Should(BeNil())
				err = testconn.RenameTable("public", "oldtable", "newtable")
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "\\d newtable")
				output, err := cmd.CombinedOutput()
				Expect(err).Should(BeNil())
				Expect(string(output)).To(ContainSubstring("public.newtable"))
			})

			It("Rename table test, special schema", func() {
				cmd := exec.Command("psql", "testdb", "-c", "CREATE SCHEMA ts; CREATE TABLE ts.oldtable(a int)")
				_, err := cmd.CombinedOutput()
				Expect(err).Should(BeNil())
				err = testconn.RenameTable("ts", "oldtable", "newtable")
				Expect(err).Should(BeNil())
				cmd = exec.Command("psql", "testdb", "-c", "\\d ts.newtable")
				output, err := cmd.CombinedOutput()
				Expect(err).Should(BeNil())
				Expect(string(output)).To(ContainSubstring("ts.newtable"))
			})

			It("Rename table test, table already exist", func() {
				cmd := exec.Command("psql", "testdb", "-c", "CREATE TABLE oldtable(a int)")
				_, err := cmd.CombinedOutput()
				Expect(err).Should(BeNil())
				err = testconn.RenameTable("public", "oldtable", "oldtable")
				Expect(err).Should(MatchError(`pq: relation "oldtable" already exists`))
			})

			It("Rename table test, table doesn't exist", func() {
				err := testconn.RenameTable("public", "notexist", "notexist2")
				Expect(err).Should(MatchError(`pq: relation "public.notexist" does not exist`))
			})

			It("Transaction Begin and Commit", func() {
				err := testconn.Begin()
				Expect(err).To(Succeed())
				tblName := "test_trans_commit"
				var testTable = []db.ColumnDesc{
					{"id", "int", true},
				}
				_, err = testconn.CreateTable(tblName, testTable)
				Expect(err).Should(BeNil())
				err = testconn.Commit()
				Expect(err).Should(BeNil())
				exists, err := testconn.CheckTableExist("public", tblName)
				Expect(err).Should(BeNil())
				Expect(exists).Should(BeTrue())
			})

			It("Transaction Begin and Rollback", func() {
				err := testconn.Begin()
				tblName := "test_trans_rollback"
				Expect(err).To(Succeed())
				var testTable = []db.ColumnDesc{
					{"id", "int", true},
				}
				_, err = testconn.CreateTable(tblName, testTable)
				Expect(err).Should(BeNil())
				err = testconn.Rollback()
				Expect(err).Should(BeNil())
				exists, err := testconn.CheckTableExist("public", tblName)
				Expect(err).Should(BeNil())
				Expect(exists).Should(BeFalse())
			})
		})
	})

	Describe("GPDBConnection test for kerberos", func() {
		var testdb string = "testdb"
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testconn, "DROP TABLE IF EXISTS kerberos_tbl;")
		})
		It("Gpss user for kerberos: gpss/localhost can connect db successfully", func() {
			//testconn is used to create role.
			kerberosUser := "gpss/localhost@GPDF.CI"
			dbConn, err := getKerberosConn(kerberosUser, testconn, testdb, "localhost")
			Expect(dbConn).ShouldNot(BeNil())
			Expect(err).Should(BeNil())
			// table kerberos_tbl is needed in next cmd
			var testTable = [...]db.ColumnDesc{
				{"c1", "int", false},
			}
			_, err = dbConn.CreateTable("kerberos_tbl", testTable[0:])
			Expect(err).Should(BeNil())
			cmd := exec.Command("psql", testdb, "-c", "\\d kerberos_tbl")
			output, err := cmd.CombinedOutput()
			Expect(err).Should(BeNil())
			Expect(strings.Contains(string(output), "Distributed by: (c1)")).To(BeTrue())
			printDBCloseFailedErr(dbConn.Close())

		})

		It("Gpss user for kerberos: gpss/localhost failed to connect to gpdb using aaaa as service name", func() {
			os.Setenv("PGKRBSRVNAME", "aaaa")
			defer os.Unsetenv("PGKRBSRVNAME")
			kerberosUser := "gpss/localhost@GPDF.CI"

			dbConn, err := getKerberosConn(kerberosUser, testconn, testdb, "localhost")
			Expect(err).ShouldNot(BeNil())
			Expect(dbConn).Should(BeNil())
		})

		It("Gpss user for kerberos: gpss/localhost connect to gpdb using gpdb as service name", func() {
			os.Setenv("PGKRBSRVNAME", "gpdb")
			defer os.Unsetenv("PGKRBSRVNAME")

			kerberosUser := "gpss/localhost@GPDF.CI"
			dbConn, err := getKerberosConn(kerberosUser, testconn, testdb, "localhost")
			Expect(dbConn).ShouldNot(BeNil())
			Expect(err).Should(BeNil())
			var testTable = [...]db.ColumnDesc{
				{"c1", "int", false},
			}
			_, err = dbConn.CreateTable("kerberos_tbl", testTable[0:])
			Expect(err).Should(BeNil())
			cmd := exec.Command("psql", testdb, "-c", "\\d kerberos_tbl")
			output, err := cmd.CombinedOutput()
			Expect(err).Should(BeNil())
			Expect(strings.Contains(string(output), "Distributed by: (c1)")).To(BeTrue())
			printDBCloseFailedErr(dbConn.Close())
		})

		//user "gpss/localhost@GPDF.CI" has no ticket to access postgres
		It("Gpss user for kerberos: gpss/127.0.0.1 can not connect db successfully as it has no principal", func() {
			kerberosUser := "gpss/127.0.0.1@GPDF.CI"
			dbConn, err := getKerberosConn(kerberosUser, testconn, testdb, "localhost")
			Expect(err).ShouldNot(BeNil())
			Expect(dbConn).Should(BeNil())
		})
	})

	Describe("GetExtTableInfo", func() {
		var conn db.GPDBConnection
		var err error
		BeforeEach(func() {
			conn, err = db.OpenDBConnFromEnv("testdb")
			Expect(err).To(Succeed())
			_, err = conn.Exec(fmt.Sprintf("DROP EXTERNAL TABLE IF EXISTS %s", `ext_get_ext_table_info_test`))
			Expect(err).To(Succeed())
		})
		AfterEach(func() {
			conn.Close()
		})

		It("Non-existing external table returns nil", func() {
			info, err := conn.GetExtTableInfo(`public`, `ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			Expect(info).To(BeNil())
		})

		It("Dropped persistent error log external table returns nil", func() {
			_, err := conn.Exec(`
CREATE EXTERNAL TABLE ext_get_ext_table_info_test
(id int, name text)
LOCATION ( 'gpfdist://filehost:8081/*.csv' )
FORMAT 'CSV' ( DELIMITER ',' )
LOG ERRORS PERSISTENTLY SEGMENT REJECT LIMIT 5`)
			Expect(err).To(Succeed())
			info, err := conn.GetExtTableInfo(`public`, `ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			Expect(info).ToNot(BeNil())

			_, err = conn.Exec(`DROP EXTERNAL TABLE ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			info, err = conn.GetExtTableInfo(`public`, `ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			Expect(info).To(BeNil())
		})

		It("called on a differnt schema than 'public'", func() {
			_, err := conn.Exec(`
DROP SCHEMA IF EXISTS ext_info_test CASCADE;
CREATE SCHEMA ext_info_test;
CREATE EXTERNAL TABLE ext_get_ext_table_info_test
(id int, name text)
LOCATION ( 'gpfdist://filehost:8081/*.csv' )
FORMAT 'CSV' ( DELIMITER ',' )
LOG ERRORS PERSISTENTLY SEGMENT REJECT LIMIT 5;
CREATE EXTERNAL TABLE ext_info_test.ext_get_ext_table_info_test
(id int, name text)
LOCATION ( 'gpfdist://filehost:8081/*.csv' )
FORMAT 'CSV' ( DELIMITER ',' )
LOG ERRORS SEGMENT REJECT LIMIT 5;`)
			Expect(err).To(Succeed())
			info, err := conn.GetExtTableInfo(`public`, `ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			Expect(info).ToNot(BeNil())
			Expect(info.LogErrors).To(Equal(db.ErrorLogPersistent))

			info, err = conn.GetExtTableInfo(`ext_info_test`, `ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			Expect(info).ToNot(BeNil())
			Expect(info.LogErrors).To(Equal(db.ErrorLogEnable))

			_, err = conn.Exec(`DROP EXTERNAL TABLE ext_info_test.ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			info, err = conn.GetExtTableInfo(`public`, `ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			Expect(info).ToNot(BeNil())

			info, err = conn.GetExtTableInfo(`ext_info_test`, `ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			Expect(info).To(BeNil())
		})

		It("External table without log", func() {
			_, err := conn.Exec(`
CREATE EXTERNAL TABLE ext_get_ext_table_info_test
(id int, name text)
LOCATION ( 'gpfdist://filehost:8081/*.csv' )
FORMAT 'CSV' ( DELIMITER ',' )`)
			Expect(err).To(Succeed())
			info, err := conn.GetExtTableInfo(`public`, `ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			Expect(info).ToNot(BeNil())
			Expect(info.LogErrors).To(Equal(db.ErrorLogDisable))
		})

		It("External table with normal log", func() {
			_, err := conn.Exec(`
CREATE EXTERNAL TABLE ext_get_ext_table_info_test
(id int, name text)
LOCATION ( 'gpfdist://filehost:8081/*.csv' )
FORMAT 'CSV' ( DELIMITER ',' )
LOG ERRORS SEGMENT REJECT LIMIT 5`)
			Expect(err).To(Succeed())
			info, err := conn.GetExtTableInfo(`public`, `ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			Expect(info).ToNot(BeNil())
			Expect(info.LogErrors).To(Equal(db.ErrorLogEnable))
		})

		It("External table with persistent log", func() {
			_, err := conn.Exec(`
CREATE EXTERNAL TABLE ext_get_ext_table_info_test
(id int, name text)
LOCATION ( 'gpfdist://filehost:8081/*.csv' )
FORMAT 'CSV' ( DELIMITER ',' )
LOG ERRORS PERSISTENTLY SEGMENT REJECT LIMIT 5`)
			Expect(err).To(Succeed())
			info, err := conn.GetExtTableInfo(`public`, `ext_get_ext_table_info_test`)
			Expect(err).To(Succeed())
			Expect(info).ToNot(BeNil())
			Expect(info.LogErrors).To(Equal(db.ErrorLogPersistent))
		})
	})
})

var _ = Describe("GPDB operation test suite unit test", func() {
	It("parseGPDBVersion", func() {
		verStr := `PostgreSQL 8.3.23 (Greenplum Database 5.25.0+dev.18.g455ab199d7 build dev) on x86_64-pc-linux-gnu`
		results := []string{verStr}
		ver, err := db.ParseGPDBVersion(results)
		Expect(err).To(Succeed())
		Expect(*ver).To(Equal(semver.Version{Major: 5, Minor: 25}))

		verStr = `PostgreSQL 9.4.24 (Greenplum Database 6.1.24+dev.85.g66ad52e0cd build dev) on x86_64-unknown-linux-gnu`
		results = []string{verStr}
		ver, err = db.ParseGPDBVersion(results)
		Expect(err).To(Succeed())
		Expect(*ver).To(Equal(semver.Version{Major: 6, Minor: 1, Patch: 24}))

		// No match should return a 0 version
		verStr = `PostgreSQL 9.4.24 (Redplum Database 6.1.24+dev.85.g66ad52e0cd build dev) on x86_64-unknown-linux-gnu`
		results = []string{verStr}
		ver, err = db.ParseGPDBVersion(results)
		Expect(err).ToNot(Succeed())
		Expect(ver).To(BeNil())

		verStr = `PostgreSQL 9.4.24 (Greenplum Database 6.9.0+dev.50.g619b6f5 build commit:619b6f572199ee1f3e2a51e4a924f6625ee1e93b) on x86_64-unknown-linux-gnu, compiled by gcc (GCC) 6.4.0, 64-bit compiled on Jul 21 20 20 07:49:55 `
		results = []string{verStr}
		ver, err = db.ParseGPDBVersion(results)
		Expect(err).To(Succeed())
		Expect(*ver).To(Equal(semver.Version{Major: 6, Minor: 9, Patch: 0}))
	})

	table.DescribeTable("test CompareFunctionArgTypes", func(result bool, raw string, argTypes ...string) {
		read := db.CompareFunctionArgTypes(raw, argTypes)
		Expect(read).To(Equal(result))
	},
		table.Entry("right args1", true, "stu anyelement, properties json", "anyelement", "json"),
		table.Entry("right args2", true, "stu anyelement", "anyelement"),
		table.Entry("wrong arg types1", false, "stu anyelement, properties json", "anyelement1", "json"),
		table.Entry("wrong arg types2", false, "stu anyelement", "anyelement1"),
		table.Entry("wrong arg types3", false, "stu anyelement, properties json", "json", "anyelement"),
		table.Entry("empty right1", true, ""),
		table.Entry("empty right2", true, " "),
		table.Entry("empty wrong1", false, "", "anyelement"),
		table.Entry("empty wrong2", false, " ", "anyelement"),
	)

	It("CheckConnection", func() {
		ctrl := gomock.NewController(testReporter)
		conn := mock.NewMockGPDBConnection(ctrl)
		defer ctrl.Finish()

		// normal
		conn.EXPECT().Select(gomock.Any(), "SELECT VERSION();").Return(nil)
		err := db.CheckConnection(conn, "127.0.0.1", "6000", 1)
		Expect(err).NotTo(HaveOccurred())

		// select version() error
		closed := false
		conn.EXPECT().Close().Do(func() {
			closed = true
		})
		conn.EXPECT().Select(gomock.Any(), "SELECT VERSION();").Return(errors.New("connection reset"))
		err = db.CheckConnection(conn, "127.0.0.1", "6000", 1)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(Equal("connection reset"))
		Expect(closed).To(BeTrue())

		// timeout
		closed = false
		conn.EXPECT().Close().Do(func() {
			closed = true
		})
		conn.EXPECT().Select(gomock.Any(), "SELECT VERSION();").Do(func(_ interface{}, _ string, _ ...interface{}) {
			time.Sleep(1200 * time.Millisecond)
		}).Return(nil)
		err = db.CheckConnection(conn, "127.0.0.1", "6000", 1)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(Equal("failed to connect to gpdb: timeout, host:127.0.0.1 port:6000"))
		Expect(closed).To(BeTrue())
	})

	table.DescribeTable("test FormatColumnsToString", func(columns []db.ColumnType, resultWithoutType, resultWithType string) {
		result := db.FormatColumnsToString(columns, false)
		Expect(result).To(Equal(resultWithoutType))
		result = db.FormatColumnsToString(columns, true)
		Expect(result).To(Equal(resultWithType))
	},
		table.Entry("nil columns", nil, "", ""),
		table.Entry("empty columns", []db.ColumnType{}, "", ""),
		table.Entry("one column", []db.ColumnType{
			db.ColumnAttribute{Type: "int", ColumnName: "a"}}, "a", "a int"),
		table.Entry("multi columns",
			[]db.ColumnType{
				db.ColumnAttribute{Type: "int", ColumnName: "a"},
				db.ColumnAttribute{Type: "string", ColumnName: "b"},
			},
			"a,b", "a int,b string"),
	)
})
