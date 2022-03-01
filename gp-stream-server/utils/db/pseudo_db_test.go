package db_test

import (
	"fmt"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var _ = Describe("PseudoDB tests", func() {
	var (
		pdb *db.PseudoDB
	)

	BeforeEach(func() {
		pdb = db.NewPseudoDB()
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

})
