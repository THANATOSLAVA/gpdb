package dataapi_test

import (
	"context"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	"google.golang.org/grpc/credentials/insecure"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	dataapiutil "github.com/pivotal/gp-stream-server/utils/dataapi"
	"google.golang.org/grpc"
)

var _ = Describe("gpss data API end2end test", func() {
	Describe("gpss data API basic test", func() {
		It("list schema with session", func() {
			c, err := dataapiutil.GetConfig("./config/listSchema.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			schemas, err := cli.ListSchema(context.Background(),
				&api.ListSchemaRequest{Session: session})
			Expect(err).To(BeNil())
			Expect(len(schemas.Schemas)).To(Equal(1))
			Expect(schemas.Schemas[0].Name).To(Equal("public"))
			Expect(schemas.Schemas[0].Owner).To(Equal("gpadmin"))
		})
		It("list table with session", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			c, err := dataapiutil.GetConfig("./config/listTable.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			tables, err := cli.ListTable(context.Background(),
				&api.ListTableRequest{Session: session, Schema: c.ListTableParam.Schema})
			Expect(err).To(BeNil())
			Expect(len(tables.Tables)).To(Equal(1))
			Expect(tables.Tables[0].Name).To(Equal("tbl_1_column_text"))
		})
		It("describe table with session", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS t2;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE t2(c1 TEXT, c2 int);")
			c, err := dataapiutil.GetConfig("./config/describeTable.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			columns, err := cli.DescribeTable(context.Background(),
				&api.DescribeTableRequest{
					Session:    session,
					SchemaName: c.DescribeTableParam.Schema,
					TableName:  c.DescribeTableParam.Table})
			Expect(err).To(BeNil())
			Expect(len(columns.Columns)).To(Equal(2))
			Expect(columns.Columns[0].Name).To(Equal("c1"))
			Expect(strings.ToLower(columns.Columns[0].DatabaseType)).To(Equal("text"))
			Expect(columns.Columns[0].HasLength).To(BeTrue())
			Expect(columns.Columns[0].Length).To(Equal(int64(9223372036854775807)))
			Expect(columns.Columns[0].HasNullable).To(BeTrue())
			Expect(columns.Columns[0].Nullable).To(BeTrue())
			Expect(columns.Columns[1].Name).To(Equal("c2"))
			Expect(strings.ToLower(columns.Columns[1].DatabaseType)).To(Equal("int4"))
			Expect(columns.Columns[1].HasLength).To(BeFalse())
			Expect(columns.Columns[1].HasNullable).To(BeTrue())
		})
	})
	Describe("gpss data API invalid operation test", func() {
		It("invalid connect parameters", func() {
			c, err := dataapiutil.GetConfig("./config/invalidConnect.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("dial tcp: lookup abc"))
			Expect(err.Error()).To(ContainSubstring("no such host"))
			Expect(session).To(BeNil())
		})
		It("invalid open: no session", func() {
			c, err := dataapiutil.GetConfig("./config/invalidOpenNoSession.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, nil, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("InvalidArgument desc = Missing Session"))
		})
		It("invalid open: no option", func() {
			c, err := dataapiutil.GetConfig("./config/invalidOpenNoOption.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			openRequest := &api.OpenRequest{
				Session: session,
			}
			_, err = cli.Open(context.Background(), openRequest)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("InvalidArgument desc = Option not provided"))
		})
		It("invalid open: columns mismatch", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS test;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test(a int) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/invalidOpenColumnMismatch.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring(`Internal desc = pq: column "b" of relation "test" does not exist`))
		})
		It("invalid listSchema: no session", func() {
			c, err := dataapiutil.GetConfig("./config/listSchemaNoSession.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			schemas, err := cli.ListSchema(context.Background(),
				&api.ListSchemaRequest{})
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("InvalidArgument desc = Missing Session"))
			Expect(schemas).To(BeNil())
		})
		It("invalid listTable: no session", func() {
			c, err := dataapiutil.GetConfig("./config/listTableNoSession.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			schemas, err := cli.ListTable(context.Background(),
				&api.ListTableRequest{})
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("InvalidArgument desc = Missing Session"))
			Expect(schemas).To(BeNil())
		})
		It("invalid describeTable: no session", func() {
			c, err := dataapiutil.GetConfig("./config/describeTableNoSession.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			schemas, err := cli.DescribeTable(context.Background(),
				&api.DescribeTableRequest{})
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("InvalidArgument desc = Missing Session"))
			Expect(schemas).To(BeNil())
		})
		It("invalid insert: no session", func() {
			c, err := dataapiutil.GetConfig("./config/insertTableNoSession.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cli.Write(context.Background(), &api.WriteRequest{})
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("InvalidArgument desc = Missing Session"))
		})
		It("invalid insert: no rows", func() {
			c, err := dataapiutil.GetConfig("./config/insertTableNoRows.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cli.Write(context.Background(), &api.WriteRequest{Session: session})
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("InvalidArgument desc = Missing Rows"))
		})
		It("invalid close: no session", func() {
			c, err := dataapiutil.GetConfig("./config/insertTableNoSession.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = dataapiutil.Close(cli, nil)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("InvalidArgument desc = Missing Session"))
		})
		It("invalid close: no open", func() {
			c, err := dataapiutil.GetConfig("./config/close.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = dataapiutil.Close(cli, session)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("Internal desc = External table has not been created for this engine yet"))
		})
	})
	Describe("gpss data API insert table test", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_int;")
			testutil.DropExternalTables(testdb)
		})
		It("gpss data API insert table normally", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			c, err := dataapiutil.GetConfig("./config/insertTable.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count))
		})
		It("gpss data API insert table statistics count", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			c, err := dataapiutil.GetConfig("./config/insertStatsCount.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			Expect(stats.ErrorCount).To(Equal(int64(1)))
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(10))
		})
		It("gpss data API insert table, error limit OK", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			c, err := dataapiutil.GetConfig("./config/insertTableErrLimitOK.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			Expect(stats.ErrorCount).To(Equal(int64(9)))
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(10))
		})
		It("gpss data API insert table, error limit count reached", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			c, err := dataapiutil.GetConfig("./config/insertTableErrLimitCountFail.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).NotTo(BeNil())
			Expect(strings.ToLower(err.Error())).To(ContainSubstring("segment reject limit reached"))
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(0))
		})
		It("gpss data API insert table, error limit percent reached", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			c, err := dataapiutil.GetConfig("./config/insertTableErrLimitPercentFail.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).NotTo(BeNil())
			Expect(strings.ToLower(err.Error())).To(ContainSubstring("segment reject limit reached"))
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(0))
		})
		It("gpss data API double insert table", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			c, err := dataapiutil.GetConfig("./config/insertTable.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count * 2))
		})
		It("gpss data API insert table in parallel for one client", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			c, err := dataapiutil.GetConfig("./config/insertTable.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			session1, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session1)
			session2, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session2)

			ch := make(chan bool)
			go func() {
				defer GinkgoRecover()
				_, err = cliExec(cli, session1, c.WriteParam, dataapiutil.InsertOperation)
				Expect(err).To(BeNil())
				ch <- true
			}()
			_, err = cliExec(cli, session2, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())

			<-ch
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count * 2))
		})
		It("gpss data API insert bit table", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE bittable(a bit(10), b varbit(10)) DISTRIBUTED BY(a);")
			defer testutil.AssertQueryRuns(testdb, "DROP TABLE bittable;")
			c, err := dataapiutil.GetConfig("./config/insertBitTable.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from bittable;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count))
		})
		It("gpss data API insert partial table", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE partialtable (a INT, b INT) DISTRIBUTED BY(a);")
			defer testutil.AssertQueryRuns(testdb, "DROP TABLE partialtable;")
			c, err := dataapiutil.GetConfig("./config/insertPartialTable.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from partialtable;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count))
		})
		It("gpss data API insert table staging schema", func() {
			testutil.AssertQueryRuns(testdb, "DROP SCHEMA IF EXISTS external;")
			testutil.AssertQueryRuns(testdb, "CREATE SCHEMA external;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			c, err := dataapiutil.GetConfig("./config/insertTableStagingSchema.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count))
			result = result[:0]
			sql := fmt.Sprintf(`SELECT count(*)
				FROM pg_class c, pg_exttable e, pg_namespace n 
				WHERE c.oid = e.reloid 
				AND c.relnamespace = n.oid
				AND n.nspname = '%s'`, c.WriteParam.StagingSchema)
			err = testdb.Select(&result, sql)
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(1))
		})
		It("gpss data API insert table dest schema", func() {
			testutil.AssertQueryRuns(testdb, "DROP SCHEMA IF EXISTS dstschema;")
			testutil.AssertQueryRuns(testdb, "CREATE SCHEMA dstschema;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE dstschema.tbl_1_column_int(a int);")
			defer testutil.AssertQueryRuns(testdb, "DROP TABLE dstschema.tbl_1_column_int;")
			c, err := dataapiutil.GetConfig("./config/insertTableDstSchema.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from dstschema.tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count))
			result = result[:0]
			sql := fmt.Sprintf(`SELECT count(*)
				FROM pg_class c, pg_exttable e, pg_namespace n 
				WHERE c.oid = e.reloid 
				AND c.relnamespace = n.oid
				AND n.nspname = '%s'`, c.WriteParam.Schema)
			err = testdb.Select(&result, sql)
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(1))
		})
		It("gpss data API abort insert table", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			c, err := dataapiutil.GetConfig("./config/insertTable.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			err = writeDataForProtobuf(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			// abort insert, data rollback
			err = dataapiutil.Abort(cli, session)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(0))
		})
		It("gpss data API insert table no close", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			c, err := dataapiutil.GetConfig("./config/insertTable.json")
			Expect(err).To(BeNil())
			address := fmt.Sprintf("%s:%d", c.Gpsshost, c.Gpssport)
			conn, err := grpc.Dial(address, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDefaultServiceConfig(dataapiutil.ServiceConfig))
			Expect(err).To(BeNil())
			cli := api.NewGpssClient(conn)
			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			err = writeDataForProtobuf(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			// close connection directly
			conn.Close()
			time.Sleep(3 * time.Second)
			// check connection number
			result := make([]int, 0)
			var sql string
			version, err := testdb.GetGPDBVersion()
			Expect(err).To(BeNil())
			if version.Major >= 6 {
				sql = "SELECT COUNT(*) FROM pg_stat_activity WHERE state = 'active';"
			} else {
				sql = "SELECT COUNT(*) FROM pg_stat_activity;"
			}
			err = testdb.Select(&result, sql)
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(1))
			result = result[:0]
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(0))
		})
	})

	Describe("gpss data API insert table with special json config", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_int;")
			testutil.DropExternalTables(testdb)
		})
		It("External table gpfdist address is invalid", func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			ctx, cancel := context.WithCancel(context.Background())
			sconfig, err := common.GetConfig("")
			Expect(err).To(BeNil())
			sconfig.Gpfdist.Host = "longhostname.example.com"
			gpsscmd, err = testutil.StartGpssServerWithConfigNoOutput(ctx, sconfig)
			Expect(err).To(BeNil())
			defer func() {
				testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
				cancel()
			}()
			c, err := dataapiutil.GetConfig("./config/insertTable.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(SatisfyAny(
				ContainSubstring("hostname cannot be resolved"),
				ContainSubstring("could not translate host name")))
			result := make([]int, 0)
			sql := "select count(*)  from pg_exttable where urilocation[1] LIKE '%gpfdist://longhostname.example.com%';"
			Expect(testdb.Select(&result, sql)).Should(Succeed())
			Expect(result[0]).To(Equal(1))
		})
		It("Gpfdist bind address is invalid", func() {
			configFile := "config/gpss_invalid_bind_address.json"
			var flag = testutil.EmptyFlag()
			flag = testutil.WithArgument(flag, configFile)
			flag = testutil.WithGpssArgsPrefix(flag)
			_, out, err := testutil.StartDefaultGpssServer(context.Background(), flag)
			Expect(err).ShouldNot(BeNil())
			outputs := make([]string, 0)
			for o := range out {
				outputs = append(outputs, o)
			}
			Expect(outputs).Should(ContainElements(
				ContainSubstring("gpfdist start failed: listen fail: listen tcp: lookup longhostname.example.com")))
		})
		It("gpss data API insert table with ssl, self-signed", func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			ctx, cancel := context.WithCancel(context.Background())
			cert := path.Join(gpssSrc, "cert/selfSigned/server.crt")
			key := path.Join(gpssSrc, "cert/selfSigned/server.key")
			ca := path.Join(gpssSrc, "cert/selfSigned/server.crt")
			sconfig.ListenAddress.Certificate = common.NewSSLConfig(cert, key, ca, "")
			gpsscmd, err := testutil.StartGpssServerWithConfigNoOutput(ctx, sconfig)
			Expect(err).To(BeNil())
			defer func() {
				testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
				cancel()
			}()
			c, err := dataapiutil.GetConfig("./config/insertTable.json")
			Expect(err).To(BeNil())
			c.CertPath = path.Join(gpssSrc, "cert/selfSigned")
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count))
		})
		It("gpss data API insert table with ssl, incorrect certificate", func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			ctx, cancel := context.WithCancel(context.Background())
			cert := path.Join(gpssSrc, "cert/incorrect_s/server.crt")
			key := path.Join(gpssSrc, "cert/incorrect_s/server.key")
			ca := path.Join(gpssSrc, "cert/incorrect_s/rootCA.pem")
			sconfig.ListenAddress.Certificate = common.NewSSLConfig(cert, key, ca, "")
			gpsscmd, err := testutil.StartGpssServerWithConfigNoOutput(ctx, sconfig)
			Expect(err).To(BeNil())
			defer func() {
				testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
				cancel()
			}()
			c, err := dataapiutil.GetConfig("./config/insertTable.json")
			Expect(err).To(BeNil())
			c.CertPath = path.Join(gpssSrc, "cert/incorrect_c")
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			_, err = dataapiutil.ConnectGpss(c, cli)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("transport: authentication handshake failed:"))
			Expect(err.Error()).To(ContainSubstring("x509: certificate signed by unknown authority"))
		})
		It("gpss data API insert table with ssl, encrypted write", func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			ctx, cancel := context.WithCancel(context.Background())
			cert := path.Join(gpssSrc, "cert/multiCA/server.crt")
			key := path.Join(gpssSrc, "cert/multiCA/server.key")
			ca := path.Join(gpssSrc, "cert/multiCA/croot.crt")
			sconfig.ListenAddress.Certificate = common.NewSSLConfig(cert, key, ca, "")
			cdd, ok := os.LookupEnv("COORDINATOR_DATA_DIRECTORY")
			if !ok {
				Fail("COORDINATOR_DATA_DIRECTORY is not set")
			}
			cert = path.Join(cdd, "gpfdists/server.crt")
			key = path.Join(cdd, "gpfdists/server.key")
			ca = path.Join(cdd, "gpfdists/root.crt")
			sconfig.Gpfdist.Certificate = common.NewSSLConfig(cert, key, ca, "")
			sconfig.Gpfdist.Host = "127.0.0.1"
			gpsscmd, err := testutil.StartGpssServerWithConfigNoOutput(ctx, sconfig)
			Expect(err).To(BeNil())
			defer func() {
				testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
				cancel()
			}()
			c, err := dataapiutil.GetConfig("./config/insertTable.json")
			Expect(err).To(BeNil())
			c.CertPath = path.Join(gpssSrc, "cert/multiCA")
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count))
		})
		It("gpss data API insert table with keepalive", func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			ctx, cancel := context.WithCancel(context.Background())
			configFile := "config/gpss_keepalive.json"
			var flag = testutil.EmptyFlag()
			flag = testutil.WithArgument(flag, configFile)
			flag = testutil.WithGpssArgsPrefix(flag)
			gpsscmd, _, err := testutil.StartDefaultGpssServer(ctx, flag)
			Expect(err).To(BeNil())
			defer func() {
				testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
				cancel()
			}()
			c, err := dataapiutil.GetConfig("./config/insertTableWithKeepalive.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			err = writeDataForProtobuf(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			// actually, keepalive has no effect for unary API's behavior.
			// run GODEBUG=http2debug=2 ginkgo to check the goAway message has been sent by server
			// wait 5s for connection idle timeout
			time.Sleep(5 * time.Second)
			_, err = dataapiutil.Close(cli, session)
			Expect(err).To(BeNil())
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count))
		})
		It("gpss data API parallel insert table", func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_int(a int);")
			ctx, cancel := context.WithCancel(context.Background())
			sconfig, err := common.GetConfig("")
			Expect(err).To(BeNil())
			sconfig.Gpfdist.ReuseTables = false
			// use global gpsscmd for restarting
			gpsscmd, err = testutil.StartGpssServerWithConfigNoOutput(ctx, sconfig)
			Expect(err).To(BeNil())
			defer func() {
				testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
				cancel()
				sconfig.Gpfdist.ReuseTables = true
				gpsscmd, err = testutil.StartGpssServerWithConfigNoOutput(totalCtx, sconfig)
				Expect(err).To(BeNil())
			}()
			c, err := dataapiutil.GetConfig("./config/insertTable.json")
			Expect(err).To(BeNil())
			cli1, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			cli2, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			session1, err := dataapiutil.ConnectGpss(c, cli1)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli1, session1)
			session2, err := dataapiutil.ConnectGpss(c, cli2)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli2, session2)
			clis := newCliList()
			clis.clients = append(clis.clients, &client{gpssClient: cli1, session: session1})
			clis.clients = append(clis.clients, &client{gpssClient: cli2, session: session2})
			err = clis.parallelInsert(c)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_int;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(c.WriteParam.TableData.Count * 2))
		}) // Note: this should be the last test case of special gpss config
	})

	Describe("gpss data API update table test", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS test;")
			testutil.DropExternalTables(testdb)
		})
		It("Update table, empty target table", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT, b TEXT, c INT) DISTRIBUTED BY(a);")
			testutil.AssertQueryRuns(testdb, "ALTER DATABASE testdb SET OPTIMIZER = OFF;")
			c, err := dataapiutil.GetConfig("./config/updateTableSingleMatchUpdate.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.UpdateOperation)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring(`Internal desc = update operation is invalid for empty table: "public"."test"`))
		})
		It("Update table, only one column in match columns and update columns", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT, b TEXT, c INT) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/updateTableSingleMatchUpdate.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			stats, err = cliExec(cli, session, c.WriteParam, dataapiutil.UpdateOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(5)))
			result := make([]struct {
				C1 int
				C2 string
				C3 int
			}, 0)
			err = testdb.Select(&result, "SELECT a AS C1, b AS C2, c AS C3 FROM test ORDER BY a;")
			Expect(err).To(BeNil())
			for i, res := range result {
				Expect(res.C1).To(Equal(i + 1))
				if i%2 == 1 {
					Expect(res.C2).To(Equal("bcd")) // updated value
					Expect(res.C3).To(Equal(1))
				} else {
					Expect(res.C2).To(Equal("abc"))
					Expect(res.C3).To(Equal(1))
				}
			}
		})
		It("Update table, single column match with condition", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT, b TEXT, c INT) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/updateTableCondition.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			stats, err = cliExec(cli, session, c.WriteParam, dataapiutil.UpdateOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(5)))
			result := make([]struct {
				C1 int
				C2 string
				C3 int
			}, 0)
			err = testdb.Select(&result, "SELECT a AS C1, b AS C2, c AS C3 FROM test ORDER BY a;")
			Expect(err).To(BeNil())
			for i, res := range result {
				Expect(res.C1).To(Equal(i + 1))
				if i >= 5 && i%2 == 1 {
					Expect(res.C2).To(Equal("bcd")) // updated value
					Expect(res.C3).To(Equal(2))
				} else {
					Expect(res.C2).To(Equal("abc"))
				}
			}
		})
		It("Update table, single column match, staging schema", func() {
			testutil.AssertQueryRuns(testdb, "DROP SCHEMA IF EXISTS external;")
			testutil.AssertQueryRuns(testdb, "CREATE SCHEMA external;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT, b TEXT, c INT) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/updateTableStagingSchema.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			stats, err = cliExec(cli, session, c.WriteParam, dataapiutil.UpdateOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(5)))
		})
		It("Update table, single column match, dest schema", func() {
			testutil.AssertQueryRuns(testdb, "DROP SCHEMA IF EXISTS dst;")
			testutil.AssertQueryRuns(testdb, "CREATE SCHEMA dst;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE dst.test (a INT, b TEXT, c INT) DISTRIBUTED BY(a);")
			defer testutil.AssertQueryRuns(testdb, "DROP TABLE dst.test;")
			c, err := dataapiutil.GetConfig("./config/updateTableDstSchema.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			stats, err = cliExec(cli, session, c.WriteParam, dataapiutil.UpdateOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(5)))
		})
		It("Update table, multi columns match", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT, b TEXT, c INT, d INT, e INT) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/updateTableMultiMatchUpdate.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			stats, err = cliExec(cli, session, c.WriteParam, dataapiutil.UpdateOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(4)))
			Expect(stats.ErrorCount).To(Equal(int64(2)))
		})
	})
	Describe("gpss data API merge table test", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS test;")
			testutil.DropExternalTables(testdb)
		})
		It("merge table, empty target table", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT, b TEXT, c INT) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/mergeTableSingleMatch.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.MergeOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(7)))
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from test;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(7))
		})
		It("merge table, single column match", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT, b TEXT, c INT) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/mergeTableSingleMatch.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			stats, err = cliExec(cli, session, c.WriteParam, dataapiutil.MergeOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(7)))
			result := make([]struct {
				C1 int
				C2 string
				C3 int
			}, 0)
			err = testdb.Select(&result, "SELECT a AS C1, b AS C2, c AS C3 FROM test ORDER BY a;")
			Expect(err).To(BeNil())
			for i, res := range result {
				Expect(res.C1).To(Equal(i + 1))
				if i >= 9 || i%2 == 1 {
					Expect(res.C2).To(Equal("bcd")) // merged value
					Expect(res.C3).To(Equal(i + 1))
				} else {
					Expect(res.C2).To(Equal("abc"))
					Expect(res.C3).To(Equal(i + 1))
				}
			}
		})
		It("merge table, single column match with condition", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT, b TEXT, c INT) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/mergeTableCondition.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			stats, err = cliExec(cli, session, c.WriteParam, dataapiutil.MergeOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(7)))
			result := make([]struct {
				C1 int
				C2 string
				C3 int
			}, 0)
			err = testdb.Select(&result, "SELECT a AS C1, b AS C2, c AS C3 FROM test ORDER BY a;")
			Expect(err).To(BeNil())
			for i, res := range result {
				Expect(res.C1).To(Equal(i + 1))
				if i >= 5 && i%2 == 1 || i == 10 {
					Expect(res.C2).To(Equal("bcd")) // merged value
				} else {
					Expect(res.C2).To(Equal("abc"))
				}
				if i < 5 || i == 10 {
					Expect(res.C3).To(Equal(1))
				} else {
					Expect(res.C3).To(Equal(2))
				}
			}
		})
		It("merge table, single column match with duplicated PK", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT PRIMARY KEY, b TEXT, c INT) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/mergeTableSingleMatchRollback.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			_, err = cliExec(cli, session, c.WriteParam, dataapiutil.MergeOperation)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring(`Internal desc = pq: duplicate key value violates unique constraint "test_pkey"`))
		})
		It("merge table, multi columns match", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT, b TEXT, c INT, d INT, e INT) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/mergeTableMultiMatch.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			stats, err = cliExec(cli, session, c.WriteParam, dataapiutil.MergeOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(6)))
			Expect(stats.ErrorCount).To(Equal(int64(2)))
			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from test;")
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(13))
		})
		It("merge table, multi columns match, error limit", func() {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE test (a INT, b TEXT, c INT, d INT, e INT) DISTRIBUTED BY(a);")
			c, err := dataapiutil.GetConfig("./config/mergeTableErrorLimit.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			stats, err := cliExec(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			Expect(stats.SuccessCount).To(Equal(int64(10)))
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.MergeOperation)
			Expect(err).To(BeNil())
			// 3 segments, error limit count is 10, 2 error rows in data file
			// So at least 10*3/2 times write operation
			for i := 0; i < 15; i++ {
				err = writeDataForProtobuf(cli, session, c.WriteParam, dataapiutil.MergeOperation)
				if err != nil {
					break
				}
			}
			Expect(err).To(BeNil()) // write error is nil
			_, err = dataapiutil.Close(cli, session)
			Expect(err).NotTo(BeNil())
			Expect(strings.ToLower(err.Error())).To(ContainSubstring("segment reject limit reached"))
		})
	})
	Describe("gpss data API format test", func() {
		It("format type is protobuf", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tf;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tf(a int);")
			c, err := dataapiutil.GetConfig("./config/formatproto.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			res, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), res)

			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT fmtopts from pg_exttable where reloid IN"+
				" (SELECT oid from pg_class where relname LIKE 'gpss%');")
			Expect(err).To(BeNil())
			fmt.Println(result)
			Expect(result[0]).To(ContainSubstring("formatter 'protobuf_in'"))
			testutil.DropExternalTables(testdb)
		})
		It("format type is csv", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tc;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tc(a int, b text);")
			testutil.DropExternalTables(testdb)
			c, err := dataapiutil.GetConfig("./config/formatcsv.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT fmtopts from pg_exttable where reloid IN"+
				" (SELECT oid from pg_class where relname LIKE 'gpss%');")
			Expect(err).To(BeNil())
			Expect(result[0]).To(ContainSubstring("delimiter ';' null '' escape '\"' quote '\"' newline 'CR'"))
			testutil.DropExternalTables(testdb)
		})
		It("format type is csv with data insert successfully", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tc;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tc(a text, b text);")

			var data []*api.RowData
			rawdata := []byte(`aaa,bbb
ccc,ddd`)
			data = append(data, &api.RowData{Data: rawdata})
			c, err := dataapiutil.GetConfig("./config/formatCsvInsert.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)

			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			res, err := cli.Write(context.Background(),
				&api.WriteRequest{
					Session: session,
					Rows:    data,
				})
			Expect(err).To(BeNil(), res)
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			var result []struct {
				A string
			}
			err = testdb.Select(&result, "SELECT a FROM tc ORDER BY a;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(2))
			Expect(result[0].A).To(Equal("aaa"))
			testutil.DropExternalTables(testdb)
		})
		It("format type is delimited", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS td;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE td(a int, b text);")
			c, err := dataapiutil.GetConfig("./config/formatdelimited.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT fmtopts from pg_exttable where reloid IN"+
				" (SELECT oid from pg_class where relname LIKE 'gpss%');")
			Expect(err).To(BeNil())
			Expect(result[0]).To(ContainSubstring("delimiter ','"))
			testutil.DropExternalTables(testdb)
		})
		It("format type is delimited with data insert successfully", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS td;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE td(a int, b text);")
			c, err := dataapiutil.GetConfig("./config/formatdelimited.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			var data []*api.RowData
			rawdata := []byte(`1,test`)
			rawdata1 := []byte(`2,test`)
			data = append(data, &api.RowData{Data: rawdata})
			data = append(data, &api.RowData{Data: rawdata1})

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)

			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			res, err := cli.Write(context.Background(),
				&api.WriteRequest{
					Session: session,
					Rows:    data,
				})
			Expect(err).To(BeNil(), res)
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			var result []struct {
				B string
			}
			err = testdb.Select(&result, "SELECT b from td;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(2))
			Expect(result[0].B).To(Equal("test"))
			testutil.DropExternalTables(testdb)
		})
		It("format type is avro with schema path set", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS ta;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE ta(a json);")
			c, err := dataapiutil.GetConfig("./config/formatAvroSchemaPath.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT fmtopts from pg_exttable where reloid IN"+
				" (SELECT oid from pg_class where relname LIKE 'gpss%');")
			Expect(err).To(BeNil())
			Expect(result[0]).To(ContainSubstring("formatter 'avro_in' schema_json_path"))
			testutil.DropExternalTables(testdb)
		})
		It("format type is avro with schema url set", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS ta;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE ta(a json);")
			c, err := dataapiutil.GetConfig("./config/formatAvroSchemaUrl.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT fmtopts from pg_exttable where reloid IN"+
				" (SELECT oid from pg_class where relname LIKE 'gpss%');")
			Expect(err).To(BeNil())
			Expect(result[0]).To(ContainSubstring("formatter 'confluent_avro_in' schema_url_0"))
			testutil.DropExternalTables(testdb)
		})
		It("format type is avro with source column name set", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS ta;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE ta(a json);")
			c, err := dataapiutil.GetConfig("./config/formatavro.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT fmtopts from pg_exttable where reloid IN"+
				" (SELECT oid from pg_class where relname LIKE 'gpss%');")
			Expect(err).To(BeNil())
			Expect(result[0]).To(ContainSubstring("formatter 'avro_in' schema_json_path"))
			fmt.Println(result)
			testutil.DropExternalTables(testdb)
		})
		It("format type is json", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tj;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tj(a json, b text);")
			c, err := dataapiutil.GetConfig("./config/formatJson.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT fmtopts from pg_exttable where reloid IN"+
				" (SELECT oid from pg_class where relname LIKE 'gpss%');")
			Expect(err).To(BeNil())
			Expect(result[0]).To(ContainSubstring("formatter 'json_in'"))
			fmt.Println(result)
			testutil.DropExternalTables(testdb)
		})
		It("format type is binary", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tb;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tb(a int, b text);")
			c, err := dataapiutil.GetConfig("./config/formatBinary.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT fmtopts from pg_exttable where reloid IN"+
				" (SELECT oid from pg_class where relname LIKE 'gpss%');")
			Expect(err).To(BeNil())
			Expect(result[0]).To(ContainSubstring("formatter 'binary_in'"))
			testutil.DropExternalTables(testdb)
		})
		It("format type is binary with data insert", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tb;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tb(b bytea);")
			c, err := dataapiutil.GetConfig("./config/formatBinaryInsert.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			var data []*api.RowData
			rawdata := []byte("abcde")
			data = append(data, &api.RowData{Data: rawdata})
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			_, err = cli.Write(context.Background(),
				&api.WriteRequest{
					Session: session,
					Rows:    data,
				})
			Expect(err).To(BeNil())
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			var result []struct {
				B string
			}
			err = testdb.Select(&result, "SELECT b from tb;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))
			testutil.DropExternalTables(testdb)
		})
		It("format type is custom", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tc;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tc(value text);")
			testutil.AssertQueryRuns(testdb, `CREATE OR REPLACE FUNCTION customfmt_in() RETURNS 
record AS '$libdir/customfmt_example.so', 'customfmt_import' LANGUAGE C STABLE;`)
			c, err := dataapiutil.GetConfig("./config/formatCustom.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			result := make([]string, 0)
			err = testdb.Select(&result, "SELECT fmtopts from pg_exttable where reloid IN"+
				" (SELECT oid from pg_class where relname LIKE 'gpss%');")
			Expect(err).To(BeNil())
			Expect(result[0]).To(ContainSubstring("formatter 'customfmt_in' func_name 'customfmt_in' prefix 'k_msg_'"))
			testutil.DropExternalTables(testdb)
		})
	})
	Describe("gpss data API format test for jsonb", func() {
		BeforeEach(func() {
			ver, err := testdb.GetGPDBVersion()
			Expect(err).To(Succeed())
			if ver.Major != 6 {
				// jsonb was introduced by gpdb6
				Skip(fmt.Sprintf("Skip jsonb tests for GPDB %v", ver))
			}
		})
		It("format type is json with data insert successfully", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tj;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tj(a text);")
			c, err := dataapiutil.GetConfig("./config/formatJsonInsert.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())

			var data []*api.RowData
			rawdata := []byte(`{"a": "\u0000", "b": 2}`)
			data = append(data, &api.RowData{Data: rawdata})
			res, err := cli.Write(context.Background(),
				&api.WriteRequest{
					Session: session,
					Rows:    data,
				})
			Expect(err).To(BeNil(), res)
			resclose, err := dataapiutil.Close(cli, session)
			Expect(err).To(BeNil(), resclose)

			var result []struct {
				A string
			}
			err = testdb.Select(&result, "SELECT a from tj;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0].A).To(Equal("{\"a\": \"\\u0000\", \"b\": 2}"))
			testutil.DropExternalTables(testdb)
		})
		It("Syntax error in json text, target column is json", func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tj;")
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tj(a json);")
			c, err := dataapiutil.GetConfig("./config/formatJsonbInsertError.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())

			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			Expect(session).NotTo(BeNil())
			defer dataapiutil.Disconnect(cli, session)
			err = dataapiutil.Open(cli, session, c.WriteParam, dataapiutil.InsertOperation)
			Expect(err).To(BeNil())

			var data []*api.RowData
			rawdata := []byte(`{"a": "x}`)
			data = append(data, &api.RowData{Data: rawdata})
			res, err := cli.Write(context.Background(),
				&api.WriteRequest{
					Session: session,
					Rows:    data,
				})
			Expect(err).To(BeNil(), res)
			_, err = dataapiutil.Close(cli, session)
			Expect(string(err.Error())).To(ContainSubstring("invalid input syntax for type json"))
			testutil.DropExternalTables(testdb)
		})
	})

	Describe("gpss data API session timeout test", func() {
		It("session timeout", func() {
			c, err := dataapiutil.GetConfig("./config/sessionTimeout.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			session, err := dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(BeNil())
			defer dataapiutil.Disconnect(cli, session)

			time.Sleep(300 * time.Millisecond)
			_, err = cli.ListSchema(context.Background(),
				&api.ListSchemaRequest{Session: session})
			Expect(err).To(BeNil())

			time.Sleep(2000 * time.Millisecond)
			_, err = cli.ListSchema(context.Background(),
				&api.ListSchemaRequest{Session: session})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("session not exists"))
		})
		It("session timeout invalid timeout", func() {
			c, err := dataapiutil.GetConfig("./config/sessionTimeoutInvalidTimeout.json")
			Expect(err).To(BeNil())
			cli, err := dataapiutil.NewClient(c, nil)
			Expect(err).To(BeNil())
			_, err = dataapiutil.ConnectGpss(c, cli)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("session timeout should be >=0"))
		})
	})
})
