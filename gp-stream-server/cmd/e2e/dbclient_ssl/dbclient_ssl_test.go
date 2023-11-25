package dbclient_ssl_test

import (
	"context"
	"os"
	"os/exec"
	"time"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	pgbcmd *exec.Cmd
)

var _ = Describe("database client <--ssl--> pgbouncer end to end tests", func() {
	BeforeEach(func() {
	})

	AfterEach(func() {
		_ = pgbcmd.Wait()
		os.RemoveAll("/tmp/pgbouncer/certs/")
		os.RemoveAll("/tmp/pgbouncer/incorrect-certs/")
	})

	table.DescribeTable("connect pgbouncer with correct ssl certs", func(pgbouncerConfigFile string) {
		err := exec.Command("bash", "./gen_correct_certs.bash", "/tmp/pgbouncer/certs").Run()
		Expect(err).To(BeNil())

		totalCtx, stopPgbouncer := context.WithTimeout(context.Background(), 2*time.Minute)
		defer stopPgbouncer()
		// start pgbouncer
		pgbcmd = exec.CommandContext(totalCtx, "pgbouncer", testutil.GetTestDataPath(pgbouncerConfigFile))
		err = pgbcmd.Start()
		Expect(err).NotTo(HaveOccurred())

		pgbouncerStartCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err = testutil.WaitForAddress(pgbouncerStartCtx, "127.0.0.1:15433")
		Expect(err).To(BeNil())

		dsn := db.NewDataSourceName("testdb", "gpadmin", "password", "127.0.0.1", 15433, "ssl_test_correct")
		_, err = db.OpenDBConn(context.Background(), dsn)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(Or(HavePrefix("remote error: tls"), ContainSubstring("rsa: verification error")))

		cert := "/tmp/pgbouncer/certs/client.pem"
		key := "/tmp/pgbouncer/certs/client.key"
		ca := "/tmp/pgbouncer/certs/ca.pem"
		dsn.CustomSSLCerts(cert, key, ca)
		_, err = db.OpenDBConn(context.Background(), dsn)
		Expect(err).To(BeNil())
	},
		table.Entry("correct certs", "pgbouncer_require_client_tls.ini"),
	)

	table.DescribeTable("connect pgbouncer with incorrect ssl certs", func(pgbouncerConfigFile string) {
		err := exec.Command("bash", "./gen_correct_certs.bash", "/tmp/pgbouncer/certs").Run()
		Expect(err).To(BeNil())
		err = exec.Command("bash", "./gen_correct_certs.bash", "/tmp/pgbouncer/incorrect-certs").Run()
		Expect(err).To(BeNil())

		// start pgbouncer
		totalCtx, stopPgbouncer := context.WithTimeout(context.Background(), 2*time.Minute)
		defer stopPgbouncer()
		pgbcmd = exec.CommandContext(totalCtx, "pgbouncer", testutil.GetTestDataPath(pgbouncerConfigFile))
		err = pgbcmd.Start()
		Expect(err).NotTo(HaveOccurred())

		pgbouncerStartCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err = testutil.WaitForAddress(pgbouncerStartCtx, "127.0.0.1:15433")
		Expect(err).To(BeNil())

		dsn := db.NewDataSourceName("testdb", "gpadmin", "password", "127.0.0.1", 15433, "ssl_test_incorrect")
		cert := "/tmp/pgbouncer/incorrect-certs/client.pem"
		key := "/tmp/pgbouncer/incorrect-certs/client.key"
		ca := "/tmp/pgbouncer/incorrect-certs/ca.pem"
		dsn.CustomSSLCerts(cert, key, ca)

		// note: environment variables are correct, dsn is incorrect;
		// we still expect an error because environment variables should be suppressed if certs are configured via dsn
		os.Setenv("PGSSLCERT", "/tmp/pgbouncer/certs/client.pem")
		os.Setenv("PGSSLKEY", "/tmp/pgbouncer/certs/client.key")
		os.Setenv("PGSSLROOTCERT", "/tmp/pgbouncer/certs/ca.pem")

		_, err = db.OpenDBConn(context.Background(), dsn)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(Or(HavePrefix("remote error: tls"), ContainSubstring("rsa: verification error")))
	},
		table.Entry("incorrect certs", "pgbouncer_require_client_tls.ini"),
	)

})
