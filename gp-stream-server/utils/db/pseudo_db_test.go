package db_test

import (
	"fmt"
	"github.com/golang/mock/gomock"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"sort"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var _ = Describe("PseudoDB tests", func() {
	var (
		pdb *db.PseudoConnection
	)

	BeforeEach(func() {
		pdb = db.NewPseudoConnection()
	})

	It("Test Append", func() {
		pdb.Append("select * from t1")
		pdb.Append("select * from %22abc%22")
		// Should skip this query
		pdb.Append("EXPLAIN select * from %22abc%22")
		pdb.Append("select a,b from %s", "t1")
		Expect(pdb.GetAllRecords()).To(Equal([]string{
			"select * from t1",
			"select * from %22abc%22",
			"select a,b from t1",
		}))
	})

	It("Test ToString", func() {
		pdb.Append("CREATE EXTENSION IF NOT EXISTS gpss;")
		pdb.Append("CREATE EXTENSION IF NOT EXISTS dataflow; ")
		pdb.Append("SELECT gpfmt_version FROM gpfmt_version();")
		pdb.Append("SELECT dataflow_version FROM dataflow_version();")
		pdb.Append("tracking table name: %s", "history_table1")
		pdb.Append("progress log file name: %s", "progress_log_file1")
		pdb.Append("select * from t1")
		pdb.Append("select * from %22abc%22")
		pdb.Append("prepare sql: select * from t1;")
		pdb.Append("teardown sql: select a,b from t1;")
		// Should skip this query
		pdb.Append("EXPLAIN select * from %22abc%22")
		pdb.Append("select a,b from %s", "t1")
		pdb.Append("error sql query: %s", "SELECT * from error_table")
		pdb.Append("clean up error table: %s", "SELECT gp_truncate_error_log(t1)")
		pdb.Append("get failing batch query: %s", "SELECT * FROM gpsstmp_e5f9799bc52f6984cbc3fe1b56472ce2")
		fmt.Println(pdb.ToString())
		Expect(pdb.ToString()).To(Equal(`tracking table name: history_table1
progress log file name: progress_log_file1

Extension version checking:
    CREATE EXTENSION IF NOT EXISTS gpss;;
    CREATE EXTENSION IF NOT EXISTS dataflow; ;
    SELECT gpfmt_version FROM gpfmt_version();;
    SELECT dataflow_version FROM dataflow_version();;

Prepare task statement:
    prepare sql: select * from t1;

SQL of job:
1.
    select * from t1;
2.
    select * from %22abc%22;
3.
    select a,b from t1;

Teardown task statment:
    teardown sql: select a,b from t1;


Check format error:
    error sql query: SELECT * from error_table;
    clean up error table: SELECT gp_truncate_error_log(t1);


Check failed batch with expression error:
    get failing batch query: SELECT * FROM gpsstmp_e5f9799bc52f6984cbc3fe1b56472ce2;
`))
	})

	It("table operations", func() {
		mockCtrl := gomock.NewController(testReporter)
		defer mockCtrl.Finish()
		mockConnection := mock.NewMockGPDBConnection(mockCtrl)
		mockConnection.EXPECT().Select(gomock.Any(), "SELECT CURRENT_SCHEMA;").Do(func(result *[]string, query string, _ ...interface{}) {
			if len(*result) == 0 {
				*result = append(*result, "public")
			}
		})
		conn := db.NewPseudoConnection()
		err := conn.SetConnection(mockConnection)
		Expect(err).NotTo(HaveOccurred())

		var tables []db.TableInfo
		tables = append(tables, db.TableInfo{Name: "table1"})
		tables = append(tables, db.TableInfo{Name: "table2"})

		var table1Columns []db.ColumnType
		table1Columns = append(table1Columns, db.ColumnAttribute{ColumnName: "a1"})
		table1Columns = append(table1Columns, db.ColumnAttribute{ColumnName: "b1"})

		mockConnection.EXPECT().ListTable("public").AnyTimes().Return(tables, nil)
		mockConnection.EXPECT().ListTable("").AnyTimes().Return(tables, nil)
		mockConnection.EXPECT().CheckTableExist("public", "table1").AnyTimes().Return(true, nil)
		mockConnection.EXPECT().CheckTableExist("", "table1").AnyTimes().Return(true, nil)
		mockConnection.EXPECT().DescribeTable("public", "table1").AnyTimes().Return(table1Columns, nil)
		mockConnection.EXPECT().DescribeTable("", "table1").AnyTimes().Return(table1Columns, nil)
		mockConnection.EXPECT().CheckTableExist("public", "table2").AnyTimes().Return(true, nil)
		mockConnection.EXPECT().CheckTableExist("", "table2").AnyTimes().Return(true, nil)
		mockConnection.EXPECT().CheckTableExist("public", "table3").AnyTimes().Return(false, nil)
		mockConnection.EXPECT().CheckTableExist("", "table3").AnyTimes().Return(false, nil)

		result, err := conn.ListTable("public")
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal(tables))
		result, err = conn.ListTable("")
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal(tables))

		exist, err := conn.CheckTableExist("public", "table1")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeTrue())
		exist, err = conn.CheckTableExist("", "table1")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeTrue())

		exist, err = conn.CheckTableExist("public", "table3")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeFalse())
		exist, err = conn.CheckTableExist("", "table3")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeFalse())

		// create table3 like table1
		q := db.NewCreateTableLikeQuery(db.NewTableExpression("public", "table3"), db.NewTableExpression("public", "table1"), true)
		_, err = conn.ExecSQLQuery(q)
		Expect(err).NotTo(HaveOccurred())

		q = db.NewCreateTableLikeQuery(db.NewTableExpression("", "table4"), db.NewTableExpression("", "table1"), true)
		_, err = conn.ExecSQLQuery(q)
		Expect(err).NotTo(HaveOccurred())

		exist, err = conn.CheckTableExist("public", "table1")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeTrue())
		exist, err = conn.CheckTableExist("", "table1")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeTrue())

		// table3 should exist here
		exist, err = conn.CheckTableExist("public", "table3")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeTrue())
		exist, err = conn.CheckTableExist("", "table3")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeTrue())

		result, err = conn.ListTable("public")
		Expect(err).NotTo(HaveOccurred())
		expected := []db.TableInfo{{Name: "table1"}, {Name: "table2"}, {Name: "table3"}, {Name: "table4"}}
		Expect(tableEqualsIgnoreOrder(result, expected)).To(BeTrue())
		result, err = conn.ListTable("")
		Expect(err).NotTo(HaveOccurred())
		expected = []db.TableInfo{{Name: "table1"}, {Name: "table2"}, {Name: "table3"}, {Name: "table4"}}
		Expect(tableEqualsIgnoreOrder(result, expected)).To(BeTrue())

		// delete table1 and table3
		_, err = conn.ExecSQLQuery(db.NewDropTableQuery(db.NewTableExpression("public", "table1"), false))
		Expect(err).NotTo(HaveOccurred())

		_, err = conn.ExecSQLQuery(db.NewDropTableQuery(db.NewTableExpression("", "table3"), false))
		Expect(err).NotTo(HaveOccurred())

		// table1 and table3 should not exist
		exist, err = conn.CheckTableExist("public", "table1")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeFalse())
		exist, err = conn.CheckTableExist("", "table1")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeFalse())

		exist, err = conn.CheckTableExist("public", "table3")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeFalse())
		exist, err = conn.CheckTableExist("", "table3")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeFalse())

		// table2 should still exist
		exist, err = conn.CheckTableExist("public", "table2")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeTrue())
		exist, err = conn.CheckTableExist("", "table2")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeTrue())

		result, err = conn.ListTable("public")
		Expect(err).NotTo(HaveOccurred())
		expected = []db.TableInfo{{Name: "table2"}, {Name: "table4"}}
		Expect(tableEqualsIgnoreOrder(result, expected)).To(BeTrue())
		result, err = conn.ListTable("")
		Expect(err).NotTo(HaveOccurred())
		expected = []db.TableInfo{{Name: "table2"}, {Name: "table4"}}
		Expect(tableEqualsIgnoreOrder(result, expected)).To(BeTrue())

		// rename table2 to table5
		err = conn.RenameTable("public", "table2", "table5")
		Expect(err).NotTo(HaveOccurred())
		exist, err = conn.CheckTableExist("public", "table2")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeFalse())
		exist, err = conn.CheckTableExist("", "table2")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeFalse())
		exist, err = conn.CheckTableExist("public", "table5")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeTrue())
		exist, err = conn.CheckTableExist("", "table5")
		Expect(err).NotTo(HaveOccurred())
		Expect(exist).To(BeTrue())

		result, err = conn.ListTable("public")
		Expect(err).NotTo(HaveOccurred())
		expected = []db.TableInfo{{Name: "table5"}, {Name: "table4"}}
		Expect(tableEqualsIgnoreOrder(result, expected)).To(BeTrue())
		result, err = conn.ListTable("public")
		Expect(err).NotTo(HaveOccurred())
		expected = []db.TableInfo{{Name: "table5"}, {Name: "table4"}}
		Expect(tableEqualsIgnoreOrder(result, expected)).To(BeTrue())
	})

	It("column operations", func() {
		mockCtrl := gomock.NewController(testReporter)
		defer mockCtrl.Finish()
		mockConnection := mock.NewMockGPDBConnection(mockCtrl)
		mockConnection.EXPECT().Select(gomock.Any(), "SELECT CURRENT_SCHEMA;").Do(func(result *[]string, query string, _ ...interface{}) {
			if len(*result) == 0 {
				*result = append(*result, "public")
			}
		})
		conn := db.NewPseudoConnection()
		err := conn.SetConnection(mockConnection)
		Expect(err).NotTo(HaveOccurred())

		var table1Columns []db.ColumnType
		table1Columns = append(table1Columns, db.ColumnAttribute{ColumnName: "a1"})
		table1Columns = append(table1Columns, db.ColumnAttribute{ColumnName: "b1"})

		mockConnection.EXPECT().DescribeTable("public", "table1").AnyTimes().Return(table1Columns, nil)
		mockConnection.EXPECT().DescribeTable("", "table1").AnyTimes().Return(table1Columns, nil)

		result, err := conn.DescribeTable("public", "table1")
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal(table1Columns))
		result, err = conn.DescribeTable("", "table1")
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal(table1Columns))

		c1 := db.NewColumnExpression("c1", "text")
		c2 := db.NewColumnExpression("c2", "text")
		_, err = conn.ExecSQLQuery(db.NewAddColumnQuery(db.NewTableExpression("public", "table1"), c1))
		Expect(err).NotTo(HaveOccurred())
		_, err = conn.ExecSQLQuery(db.NewAddColumnQuery(db.NewTableExpression("", "table1"), c2))
		Expect(err).NotTo(HaveOccurred())

		expected := []db.ColumnAttribute{{ColumnName: "a1"}, {ColumnName: "b1"}, {ColumnName: "c1"}, {ColumnName: "c2"}}
		result, err = conn.DescribeTable("public", "table1")
		Expect(err).NotTo(HaveOccurred())
		Expect(columnEqualsIgnoreOrder(result, expected)).To(BeTrue())
		result, err = conn.DescribeTable("", "table1")
		Expect(err).NotTo(HaveOccurred())
		Expect(columnEqualsIgnoreOrder(result, expected)).To(BeTrue())
	})
})

func tableEqualsIgnoreOrder(t1 []db.TableInfo, t2 []db.TableInfo) bool {
	if len(t1) != len(t2) {
		return false
	}
	sort.Slice(t1, func(i, j int) bool {
		return t1[i].Name < t1[j].Name
	})
	sort.Slice(t2, func(i, j int) bool {
		return t2[i].Name < t2[j].Name
	})
	for i := 0; i < len(t1); i++ {
		if t1[i] != t2[i] {
			return false
		}
	}
	return true
}

func columnEqualsIgnoreOrder(t1 []db.ColumnType, t2 []db.ColumnAttribute) bool {
	if len(t1) != len(t2) {
		return false
	}
	sort.Slice(t1, func(i, j int) bool {
		return t1[i].Name() < t1[j].Name()
	})
	sort.Slice(t2, func(i, j int) bool {
		return t2[i].Name() < t2[j].Name()
	})
	for i := 0; i < len(t1); i++ {
		if t1[i] != t2[i] {
			return false
		}
	}
	return true
}
