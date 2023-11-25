package db

import (
	"testing"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/stretchr/testify/assert"
)

func TestDataSourceName_FormatDSN(t *testing.T) {
	cases := []struct {
		dbname     string
		user       string
		password   string
		host       string
		appname    string
		port       int
		disableSSL bool
		fullSSL    bool
		sslConfig  *common.SSLConfig
		expected   string
	}{
		{"testdb", "gpadmin", "password123", "127.0.0.1", "appName", 5432, false, false,
			&common.SSLConfig{CertFile: "/tmp/client.crt", KeyFile: "/tmp/client.key", CAFile: "/tmp/ca.crt"},
			"dbname=testdb user=gpadmin password=password123 host=127.0.0.1 port=5432 krbsrvname=postgres application_name=appName",
		},
		{"testdb", "gpadmin", "password123", "127.0.0.1", "appName", 0, false, false,
			&common.SSLConfig{CertFile: "/tmp/client.crt", KeyFile: "/tmp/client.key", CAFile: "/tmp/ca.crt"},
			"dbname=testdb user=gpadmin password=password123 host=127.0.0.1 krbsrvname=postgres application_name=appName",
		},
		{"testdb", "gpadmin", "password123", "127.0.0.1", "appName", 5432, false, false,
			nil, "dbname=testdb user=gpadmin password=password123 host=127.0.0.1 port=5432 krbsrvname=postgres application_name=appName",
		},
		{"testdb", "gpadmin", "", "127.0.0.1", "appName", 5432, false, false,
			&common.SSLConfig{CertFile: "/tmp/client.crt", KeyFile: "/tmp/client.key", CAFile: "/tmp/ca.crt"},
			"dbname=testdb user=gpadmin host=127.0.0.1 port=5432 krbsrvname=postgres application_name=appName",
		},
		{"testdb", "gpadmin", "password123", "127.0.0.1", "appName", 5432, true, false,
			&common.SSLConfig{CertFile: "/tmp/client.crt", KeyFile: "/tmp/client.key", CAFile: "/tmp/ca.crt"},
			"dbname=testdb user=gpadmin password=password123 host=127.0.0.1 port=5432 sslmode=disable krbsrvname=postgres application_name=appName",
		},
		{"testdb", "gpadmin", "password123", "127.0.0.1", "appName", 5432, false, true,
			&common.SSLConfig{CertFile: "/tmp/client.crt", KeyFile: "/tmp/client.key", CAFile: "/tmp/ca.crt"},
			"dbname=testdb user=gpadmin password=password123 host=127.0.0.1 port=5432 sslmode=verify-full krbsrvname=postgres application_name=appName",
		},
		{"testdb", "gpadmin", "password123", "127.0.0.1", "appName", 5432, false, false,
			&common.SSLConfig{CertFile: "/tmp/client.crt", KeyFile: "/tmp/client.key", CAFile: "/tmp/ca.crt", DBClientShared: false},
			"dbname=testdb user=gpadmin password=password123 host=127.0.0.1 port=5432 krbsrvname=postgres application_name=appName",
		},
		{"testdb", "gpadmin", "password123", "127.0.0.1", "appName", 5432, false, false,
			&common.SSLConfig{CertFile: "/tmp/client.crt", KeyFile: "/tmp/client.key", CAFile: "/tmp/ca.crt", DBClientShared: true},
			"dbname=testdb user=gpadmin password=password123 host=127.0.0.1 port=5432 sslcert=/tmp/client.crt sslkey=/tmp/client.key sslrootcert=/tmp/ca.crt krbsrvname=postgres application_name=appName",
		},
		{"testdb", "gpadmin", "password123", "127.0.0.1", "appName", 5432, false, false,
			&common.SSLConfig{CertFile: "/tmp/my data/client.crt", KeyFile: "/tmp/client.key", CAFile: "/tmp/ca.crt", DBClientShared: true},
			"dbname=testdb user=gpadmin password=password123 host=127.0.0.1 port=5432 sslcert=/tmp/my\\ data/client.crt sslkey=/tmp/client.key sslrootcert=/tmp/ca.crt krbsrvname=postgres application_name=appName",
		},
	}

	for _, c := range cases {
		dsn := NewDataSourceName(c.dbname, c.user, c.password, c.host, c.port, c.appname)
		if c.disableSSL {
			dsn.DisableSSL()
		}
		if c.fullSSL {
			dsn.EnableFullSSL()
		}
		if c.sslConfig != nil && c.sslConfig.DBClientShared {
			dsn.CustomSSLCerts(c.sslConfig.CertFile, c.sslConfig.KeyFile, c.sslConfig.CAFile)
		}
		assert.Equal(t, c.expected, dsn.formatDSN())
	}
}
