package loader

import (
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/dbconn"
	. "github.com/greenplum-db/gpss/kafka/config"
)

func InsertOneRowIntoTable(rowContent string, config *Config) {

	dbname := config.Database
	tableName := config.Kafka.Output.Table
	testdbConn := dbconn.NewDBConn(dbname, config.User, config.Host, config.Port)
	testdbConn.MustConnect(1)
	insertQuery := fmt.Sprintf("INSERT INTO %s VALUES('%s');", tableName, rowContent)
	result, err := testdbConn.Exec(insertQuery)
	if err != nil {
		fmt.Printf("Insert error:%v \n", err)
	}

	rowsInserted, _ := result.RowsAffected()
	fmt.Printf("Inserted %d rows\n", rowsInserted)
}
