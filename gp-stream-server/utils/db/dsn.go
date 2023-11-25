package db

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"

	"github.com/jmoiron/sqlx"
)

// DataSourceName (dsn) is a string that has an associated data structure used to describe a connection to a data source
// This is an implementation for PostgreSQL, see:https://pkg.go.dev/github.com/lib/pq#hdr-Connection_String_Parameters
type DataSourceName struct {
	databaseName        string `driver-property:"dbname"`
	user                string `driver-property:"user"`
	password            string `driver-property:"password"`
	host                string `driver-property:"host"`
	port                string `driver-property:"port"`
	sslMode             string `driver-property:"sslmode"`
	sslCertFile         string `driver-property:"sslcert"`
	sslKeyFile          string `driver-property:"sslkey"`
	sslCAFile           string `driver-property:"sslrootcert"`
	kerberosServiceName string `driver-property:"krbsrvname"`
	applicationName     string `driver-property:"application_name"`
}

func NewDataSourceName(dbname, username, password, host string, port int, applicationName string) *DataSourceName {
	kerberosServiceName, ok := os.LookupEnv("PGKRBSRVNAME")
	if !ok {
		kerberosServiceName = "postgres"
	}
	dsn := &DataSourceName{
		databaseName:        dbname,
		user:                username,
		password:            password,
		host:                host,
		kerberosServiceName: kerberosServiceName,
		applicationName:     applicationName,
	}
	if port > 0 {
		dsn.port = strconv.Itoa(port)
	}
	return dsn
}

func (dsn *DataSourceName) CustomSSLCerts(sslCertFile, sslKeyFile, sslCAFile string) {
	dsn.sslCertFile = sslCertFile
	dsn.sslKeyFile = sslKeyFile
	dsn.sslCAFile = sslCAFile
}

func (dsn *DataSourceName) DisableSSL() {
	dsn.sslMode = "disable"
}

func (dsn *DataSourceName) EnableFullSSL() {
	dsn.sslMode = "verify-full"
}

func (dsn *DataSourceName) formatDSN() string {
	normalizer := strings.NewReplacer(` `, `\ `, `'`, `\'`, `\`, `\\`)
	var properties []string
	v := reflect.ValueOf(dsn).Elem()
	for i, len := 0, v.NumField(); i < len; i++ {
		t, f := v.Type().Field(i), v.Field(i)
		key := t.Tag.Get("driver-property")
		value := f.String()
		if value != "" {
			properties = append(properties, fmt.Sprintf("%s=%s", key, normalizer.Replace(value)))
		}
	}
	return strings.Join(properties, " ")
}

func (dsn *DataSourceName) Open() (*sqlx.DB, error) {
	return sqlx.Open("postgres", dsn.formatDSN())
}

func (dsn *DataSourceName) Host() string {
	return dsn.host
}

func (dsn *DataSourceName) Port() string {
	return dsn.port
}
