package db

import (
	"fmt"
	"math"
	"os/exec"
	"strings"
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestDBOperation(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "GPDB operation  Suite")
}

var _ = Describe("GPDB operation test suite", func() {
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

	Describe("GPDBConnection test suite", func() {
		Context("Succeed", func() {
			It("CheckTableExist for table doesn't exist", func() {
				cmd := exec.Command("psql", "testdb", "-c", "DROP TABLE IF EXISTS test_tbl")
				err := cmd.Run()
				Expect(err).Should(BeNil())
				exists, err := testconn.CheckTableExist("public", "test_tbl")
				Expect(exists).Should(Equal(false))
				Expect(err).Should(BeNil())
			})

			It("CheckTableExist for table exists", func() {
				cmd := exec.Command("psql", "testdb", "-c", "create table test_tbl(a int)")
				err := cmd.Run()
				Expect(err).Should(BeNil())
				exists, _ := testconn.CheckTableExist("public", "test_tbl")
				Expect(exists).Should(Equal(true))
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
					  c6 bit(88), c7 numeric(5,3), c8 int not null);`)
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

			It("Create heap table", func() {
				cmd := exec.Command("psql", "testdb", "-c", "create table test_tbl_create(c1 int, c2 int)")
				err := cmd.Run()
				Expect(err).Should(BeNil())

				tblDesc := CreateTableDesc{
					TableName:  "test_tbl_create_new",
					SchemaName: "public",
					DstTable:   "test_tbl_create",
					DstSchema:  "public",
				}
				tableIdentifier, err := testconn.CreateTable(&tblDesc)
				Expect(err).Should(BeNil())
				Expect(tableIdentifier).Should(Equal(`"public"."test_tbl_create_new"`))

				exists, _ := testconn.CheckTableExist("public", "test_tbl_create_new")
				Expect(exists).Should(Equal(true))
			})

			It("Create external table", func() {
				cmd := exec.Command("psql", "testdb", "-c", "create table test_tbl_create_ext(c1 int, c2 int)")
				err := cmd.Run()
				Expect(err).Should(BeNil())

				tblDesc := CreateTableDesc{
					TableName:  "test_tbl_create_ext_new",
					SchemaName: "public",
					DstTable:   "test_tbl_create_ext",
					DstSchema:  "public",
					ExtDesc: &ExternalTableDesc{
						Location:             "gpfdist://localhost:8080/a.csv",
						Format:               "text",
						Options:              "HEADER",
						ErrorLimitCount:      100,
						ErrorLimitPercentage: 20,
					},
				}
				tableIdentifier, err := testconn.CreateTable(&tblDesc)
				Expect(err).Should(BeNil())
				Expect(tableIdentifier).Should(Equal(`"public"."test_tbl_create_ext_new"`))

				exists, _ := testconn.CheckTableExist("public", "test_tbl_create_ext_new")
				Expect(exists).Should(Equal(true))
			})

			It("Insert one row into table", func() {
				cmd := exec.Command("psql", "testdb", "-c", "create table test_tbl_insert(c1 text)")
				err := cmd.Run()
				Expect(err).Should(BeNil())

				content := "test string"
				result, err := testconn.InsertOneRowIntoTable("public", "test_tbl_insert", content)
				Expect(err).Should(BeNil())
				Expect(result.RowsAffected()).Should(Equal(int64(1)))

				cmd = exec.Command("psql", "testdb", "-t", "-c", "select * from test_tbl_insert")
				output, err := cmd.CombinedOutput()
				Expect(err).Should(BeNil())
				Expect(strings.TrimSpace(string(output))).Should(Equal(content))

			})

		})
	})
})
