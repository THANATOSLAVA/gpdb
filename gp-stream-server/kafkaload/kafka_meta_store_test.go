package kafkaload

import (
	"fmt"

	gomock "github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var _ = Describe("merge metadata test", func() {
	var ctrl *gomock.Controller
	var conn *db.MockGPDBConnection
	var config *kafkaconfig.Config
	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		conn = db.NewMockGPDBConnection(ctrl)
		config = &kafkaconfig.Config{}
		config.DBConnection.Database = "testdb"
		config.Kafka.Input.Source.Topic = "topic"
		config.Kafka.Output.Table = "table"
		config.Kafka.Metadata.Schema = "schema"
	})
	It("Rename history table, v130 doesn't exist", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}

		//defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
		v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
		conn.EXPECT().Begin()
		conn.EXPECT().CheckTableExist(config.Kafka.Metadata.Schema, v130Table).Return(false, nil)
		conn.EXPECT().Commit()
		Expect(ms.migrateExistMeta()).To(BeNil())
	})

	It("Rename history table, default doesn't exist", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}
		defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
		v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
		schema := config.Kafka.Metadata.Schema
		conn.EXPECT().Begin()
		conn.EXPECT().CheckTableExist(schema, v130Table).Return(true, nil)
		conn.EXPECT().CheckTableExist(schema, defaultTable).Return(false, nil)
		conn.EXPECT().RenameTable(schema, v130Table, defaultTable).Return(nil)
		conn.EXPECT().Commit()
		Expect(ms.migrateExistMeta()).To(BeNil())
	})

	It("Rename history table, default table exist", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}
		defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
		v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
		deprecate := config.NewV130HistoryTableProvider().GetDeprecatedHistoryTable()
		schema := config.Kafka.Metadata.Schema
		conn.EXPECT().Begin()
		conn.EXPECT().CheckTableExist(schema, v130Table).Return(true, nil)
		conn.EXPECT().CheckTableExist(schema, defaultTable).Return(true, nil)

		sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s",
			db.GetQuotedSchemaTable(schema, defaultTable),
			db.GetQuotedSchemaTable(schema, v130Table))
		conn.EXPECT().Exec(sql).Return(nil, nil)

		conn.EXPECT().RenameTable(schema, v130Table, deprecate).Return(nil)
		conn.EXPECT().Commit()
		Expect(ms.migrateExistMeta()).To(BeNil())
	})

	It("Rename history table, default table exist, insert error", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}
		defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
		v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
		schema := config.Kafka.Metadata.Schema
		conn.EXPECT().Begin()
		conn.EXPECT().CheckTableExist(schema, v130Table).Return(true, nil)
		conn.EXPECT().CheckTableExist(schema, defaultTable).Return(true, nil)

		sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s",
			db.GetQuotedSchemaTable(schema, defaultTable),
			db.GetQuotedSchemaTable(schema, v130Table))
		insertError := fmt.Errorf("insert error")
		conn.EXPECT().Exec(sql).Return(nil, insertError)

		conn.EXPECT().Rollback()
		err := ms.migrateExistMeta()
		Expect(err).NotTo(BeNil())

		Expect(err.Error()).To(ContainSubstring(insertError.Error()))
	})
})
