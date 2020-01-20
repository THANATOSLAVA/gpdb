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
		config.Kafka.Source.Topic = "topic"
		config.Kafka.Output.Table = "table"
		config.Kafka.Metadata.Schema = "meta"
		config.Kafka.Output.Schema = "output"
	})
	It("V1.3.1: Rename history table, v130 doesn't exist", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}

		//defaultTable := config.NewV126HistoryTableProvider().GetHistoryTable()
		v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
		conn.EXPECT().Begin()
		conn.EXPECT().CheckTableExist(config.Kafka.Metadata.Schema, v130Table).Return(false, nil)
		conn.EXPECT().Commit()
		Expect(ms.migrateExistMetaAtV131()).To(BeNil())
	})

	It("V1.3.1: Rename history table, default doesn't exist", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}
		defaultTable := config.NewV126HistoryTableProvider().GetHistoryTable()
		v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
		schema := config.Kafka.Metadata.Schema
		conn.EXPECT().Begin()
		conn.EXPECT().CheckTableExist(schema, v130Table).Return(true, nil)
		conn.EXPECT().CheckTableExist(schema, defaultTable).Return(false, nil)
		conn.EXPECT().RenameTable(schema, v130Table, defaultTable).Return(nil)
		conn.EXPECT().Commit()
		Expect(ms.migrateExistMetaAtV131()).To(BeNil())
	})

	It("V1.3.1: Rename history table, default table exist", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}
		defaultTable := config.NewV126HistoryTableProvider().GetHistoryTable()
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
		Expect(ms.migrateExistMetaAtV131()).To(BeNil())
	})

	It("V1.3.1: Rename history table, default table exist, insert error", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}
		defaultTable := config.NewV126HistoryTableProvider().GetHistoryTable()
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
		err := ms.migrateExistMetaAtV131()
		Expect(err).NotTo(BeNil())

		Expect(err.Error()).To(ContainSubstring(insertError.Error()))
	})

	It("V1.3.2: Rename history table, only v131 table exist", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}

		defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
		v131Table := config.NewV126HistoryTableProvider().GetHistoryTable()
		schema := config.Kafka.Metadata.Schema
		conn.EXPECT().CheckTableExist(schema, defaultTable).Return(false, nil)
		conn.EXPECT().CheckTableExist(schema, v131Table).Return(true, nil)
		conn.EXPECT().RenameTable(schema, v131Table, defaultTable).Return(nil)
		Expect(ms.migrateExistMetaAtV132()).To(BeNil())
	})

	It("V1.3.2: do nothing when v131 and v132 table both do not exist", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}

		defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
		v131Table := config.NewV126HistoryTableProvider().GetHistoryTable()
		schema := config.Kafka.Metadata.Schema
		conn.EXPECT().CheckTableExist(schema, defaultTable).Return(false, nil)
		conn.EXPECT().CheckTableExist(schema, v131Table).Return(false, nil)
		Expect(ms.migrateExistMetaAtV132()).To(BeNil())
	})

	It("V1.3.2: do nothing when v131 does not exist and v132 exists", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}

		defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
		v131Table := config.NewV126HistoryTableProvider().GetHistoryTable()
		schema := config.Kafka.Metadata.Schema
		conn.EXPECT().CheckTableExist(schema, defaultTable).Return(true, nil)
		conn.EXPECT().CheckTableExist(schema, v131Table).Return(false, nil)
		Expect(ms.migrateExistMetaAtV132()).To(BeNil())
	})

	It("V1.3.2: merge v131 into v132  when v131 and v132 table both exist", func() {
		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}

		defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
		v131Table := config.NewV131HistoryTableProvider().GetHistoryTable()
		deprecate := config.NewV131HistoryTableProvider().GetDeprecatedHistoryTable()
		schema := config.Kafka.Metadata.Schema
		conn.EXPECT().Begin()
		conn.EXPECT().CheckTableExist(schema, v131Table).Return(true, nil)
		conn.EXPECT().CheckTableExist(schema, defaultTable).Return(true, nil)

		sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s",
			db.GetQuotedSchemaTable(schema, defaultTable),
			db.GetQuotedSchemaTable(schema, v131Table))
		conn.EXPECT().Exec(sql).Return(nil, nil)

		conn.EXPECT().RenameTable(schema, v131Table, deprecate).Return(nil)
		conn.EXPECT().Commit()
		err := ms.migrateExistMetaAtV132()
		Expect(err).To(BeNil())
	})

	It("V1.3.2: rename table twice when starting a job if no v1.3.1 table was found", func() {
		config.Kafka.Output.Schema = config.Kafka.Metadata.Schema
		defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
		v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
		Expect(defaultTable).To(Equal(v130Table))
		v131Table := config.NewV131HistoryTableProvider().GetHistoryTable()
		Expect(v131Table).NotTo(Equal(v130Table))

		ms := &KafkaMetaStore{
			config: config,
			conn:   conn,
		}

		conn.EXPECT().Begin()
		conn.EXPECT().Commit()
		schema := config.Kafka.Metadata.Schema
		conn.EXPECT().CheckTableExist(schema, v130Table).Return(true, nil)
		conn.EXPECT().CheckTableExist(schema, v131Table).Return(false, nil)
		conn.EXPECT().CheckTableExist(schema, v131Table).Return(false, nil)
		conn.EXPECT().CheckTableExist(schema, defaultTable).Return(false, nil)
		conn.EXPECT().RenameTable(schema, v130Table, v131Table).Return(nil)
		conn.EXPECT().RenameTable(schema, v131Table, defaultTable).Return(nil)
		Expect(ms.migrateExistMeta()).To(BeNil())
	})

})
