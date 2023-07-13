package kafkaload

import (
	"fmt"
	"testing"

	gomock "github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
)

func init() {
	// logger for kafkaload unit test
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameKafkaloadTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
}

var _ = Describe("kafka history store test", func() {
	Describe("merge metadata test", func() {
		var ctrl *gomock.Controller
		var conn *mock.MockGPDBConnection
		var config *kafkaconfig.ForeignSourceJobConfig
		BeforeEach(func() {
			ctrl = gomock.NewController(T)
			conn = mock.NewMockGPDBConnection(ctrl)
			config = &kafkaconfig.ForeignSourceJobConfig{}
			config.DBConnection.Database = "testdb"
			config.Source.Topic = "topic"
			config.Output = &shared.ConfigGreenplumOutput{}
			config.Output.Table = "table"
			config.Metadata.Schema = "meta"
			config.Output.Schema = "output"
		})
		It("V1.3.1: Rename history table, v130 doesn't exist", func() {
			// all ms should be created by NewXXX function
			ms := &KafkaHistoryStore{
				config: config,
				conn:   conn,
			}
			//defaultTable := config.NewV126HistoryTableProvider().GetHistoryTable()
			v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
			conn.EXPECT().Begin().AnyTimes()
			conn.EXPECT().CheckTableExist(config.Metadata.Schema, v130Table).Return(false, nil)
			conn.EXPECT().Commit().AnyTimes()
			Expect(ms.migrateExistMetaAtV131()).To(BeNil())
		})

		It("V1.3.1: Rename history table, default doesn't exist", func() {
			ms := &KafkaHistoryStore{
				config: config,
				conn:   conn,
			}
			defaultTable := config.NewV126HistoryTableProvider().GetHistoryTable()
			v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
			schema := config.Metadata.Schema
			conn.EXPECT().Begin().AnyTimes()
			conn.EXPECT().CheckTableExist(schema, v130Table).Return(true, nil)
			conn.EXPECT().CheckTableExist(schema, defaultTable).Return(false, nil)
			conn.EXPECT().RenameTable(schema, v130Table, defaultTable).Return(nil)
			conn.EXPECT().Commit().AnyTimes()
			Expect(ms.migrateExistMetaAtV131()).To(BeNil())
		})

		It("V1.3.1: Rename history table, default table exist", func() {
			ms := &KafkaHistoryStore{
				config: config,
				conn:   conn,
			}
			defaultTable := config.NewV126HistoryTableProvider().GetHistoryTable()
			v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
			deprecate := config.NewV130HistoryTableProvider().GetDeprecatedHistoryTable()
			schema := config.Metadata.Schema
			conn.EXPECT().Begin().AnyTimes()
			conn.EXPECT().CheckTableExist(schema, v130Table).Return(true, nil)
			conn.EXPECT().CheckTableExist(schema, defaultTable).Return(true, nil)

			sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s",
				db.GetQuotedSchemaTable(schema, defaultTable),
				db.GetQuotedSchemaTable(schema, v130Table))
			conn.EXPECT().Exec(sql).Return(nil, nil)

			conn.EXPECT().RenameTable(schema, v130Table, deprecate).Return(nil)
			conn.EXPECT().Commit().AnyTimes()
			Expect(ms.migrateExistMetaAtV131()).To(BeNil())
		})

		It("V1.3.1: Rename history table, default table exist, insert error", func() {
			ms := &KafkaHistoryStore{
				config: config,
				conn:   conn,
			}
			defaultTable := config.NewV126HistoryTableProvider().GetHistoryTable()
			v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
			schema := config.Metadata.Schema
			conn.EXPECT().Begin().AnyTimes()
			conn.EXPECT().CheckTableExist(schema, v130Table).Return(true, nil)
			conn.EXPECT().CheckTableExist(schema, defaultTable).Return(true, nil)

			sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s",
				db.GetQuotedSchemaTable(schema, defaultTable),
				db.GetQuotedSchemaTable(schema, v130Table))
			insertError := fmt.Errorf("insert error")
			conn.EXPECT().Exec(sql).Return(nil, insertError)

			conn.EXPECT().Rollback().AnyTimes()
			err := ms.migrateExistMetaAtV131()
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring(insertError.Error()))
		})

		It("V1.3.2: Rename history table, only v131 table exist", func() {
			ms := &KafkaHistoryStore{
				config: config,
				conn:   conn,
			}
			defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
			v131Table := config.NewV126HistoryTableProvider().GetHistoryTable()
			schema := config.Metadata.Schema
			conn.EXPECT().CheckTableExist(schema, defaultTable).Return(false, nil)
			conn.EXPECT().CheckTableExist(schema, v131Table).Return(true, nil)
			conn.EXPECT().RenameTable(schema, v131Table, defaultTable).Return(nil)
			Expect(ms.migrateExistMetaAtV132()).To(BeNil())
		})

		It("V1.3.2: do nothing when v131 and v132 table both do not exist", func() {
			ms := &KafkaHistoryStore{
				config: config,
				conn:   conn,
			}
			defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
			v131Table := config.NewV126HistoryTableProvider().GetHistoryTable()
			schema := config.Metadata.Schema
			conn.EXPECT().CheckTableExist(schema, defaultTable).Return(false, nil)
			conn.EXPECT().CheckTableExist(schema, v131Table).Return(false, nil)
			Expect(ms.migrateExistMetaAtV132()).To(BeNil())
		})

		It("V1.3.2: do nothing when v131 does not exist and v132 exists", func() {
			ms := &KafkaHistoryStore{
				config: config,
				conn:   conn,
			}
			defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
			v131Table := config.NewV126HistoryTableProvider().GetHistoryTable()
			schema := config.Metadata.Schema
			conn.EXPECT().CheckTableExist(schema, defaultTable).Return(true, nil)
			conn.EXPECT().CheckTableExist(schema, v131Table).Return(false, nil)
			Expect(ms.migrateExistMetaAtV132()).To(BeNil())
		})

		It("V1.3.2: merge v131 into v132  when v131 and v132 table both exist", func() {
			ms := &KafkaHistoryStore{
				config: config,
				conn:   conn,
			}
			defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
			v131Table := config.NewV131HistoryTableProvider().GetHistoryTable()
			deprecate := config.NewV131HistoryTableProvider().GetDeprecatedHistoryTable()
			schema := config.Metadata.Schema
			conn.EXPECT().Begin().AnyTimes()
			conn.EXPECT().CheckTableExist(schema, v131Table).Return(true, nil)
			conn.EXPECT().CheckTableExist(schema, defaultTable).Return(true, nil)

			sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s",
				db.GetQuotedSchemaTable(schema, defaultTable),
				db.GetQuotedSchemaTable(schema, v131Table))
			conn.EXPECT().Exec(sql).Return(nil, nil)

			conn.EXPECT().RenameTable(schema, v131Table, deprecate).Return(nil)
			conn.EXPECT().Commit().AnyTimes()
			err := ms.migrateExistMetaAtV132()
			Expect(err).To(BeNil())
		})

		It("V1.3.2: no need to rename table twice when starting a job which output schema equal to meta schema, and no v1.2.6 table was found", func() {
			config.Output.Schema = config.Metadata.Schema
			defaultTable := config.NewDefaultHistoryTableProvider().GetHistoryTable()
			v130Table := config.NewV130HistoryTableProvider().GetHistoryTable()
			Expect(defaultTable).To(Equal(v130Table))
			v131Table := config.NewV131HistoryTableProvider().GetHistoryTable()
			Expect(v131Table).NotTo(Equal(v130Table))
			ms := &KafkaHistoryStore{
				config: config,
				conn:   conn,
			}
			conn.EXPECT().Begin()
			conn.EXPECT().Commit()
			schema := config.Metadata.Schema
			conn.EXPECT().CheckTableExist(schema, v131Table).Return(false, nil)
			Expect(ms.migrateExistMeta()).To(BeNil())
		})
	})

	Describe("lock/unlock table test", func() {
		var ctrl *gomock.Controller
		var conn *mock.MockGPDBConnection
		var config *kafkaconfig.ForeignSourceJobConfig
		sid := -6524130048249303016
		BeforeEach(func() {
			ctrl = gomock.NewController(T)
			conn = mock.NewMockGPDBConnection(ctrl)
			config = &kafkaconfig.ForeignSourceJobConfig{}
			config.DBConnection.Database = "testdb"
			config.Source.Topic = "topic"
			config.Output = &shared.ConfigGreenplumOutput{}
			config.Output.Table = "table"
			config.Metadata.Schema = "meta"
			config.Output.Schema = "output"
		})
		It("lock table successfully", func() {
			hs := &KafkaHistoryStore{
				config:        config,
				conn:          conn,
				targetOffsets: make([]tableOffsets, 0),
			}
			sql := fmt.Sprintf("SELECT pg_try_advisory_lock(%d)", sid)
			conn.EXPECT().Select(gomock.Any(), sql).Do(func(s interface{}, sql string, args ...interface{}) {
				locked := s.(*[]bool)
				*locked = append(*locked, true)
			})
			err := hs.LockHistory()
			Expect(err).ToNot(HaveOccurred())
		})
		It("lock the locked table", func() {
			hs := &KafkaHistoryStore{
				config:        config,
				conn:          conn,
				targetOffsets: make([]tableOffsets, 0),
			}
			sql := fmt.Sprintf("SELECT pg_try_advisory_lock(%d)", sid)
			conn.EXPECT().Select(gomock.Any(), sql).Do(func(s interface{}, sql string, args ...interface{}) {
				locked := s.(*[]bool)
				*locked = append(*locked, true)
			})
			err := hs.LockHistory()
			Expect(err).ToNot(HaveOccurred())
			conn.EXPECT().Select(gomock.Any(), sql).Do(func(s interface{}, sql string, args ...interface{}) {
				locked := s.(*[]bool)
				*locked = append(*locked, false)
			})
			err = hs.LockHistory()
			Expect(err).To(HaveOccurred())
		})
		It("lock then unlock table", func() {
			hs := &KafkaHistoryStore{
				config:        config,
				conn:          conn,
				targetOffsets: make([]tableOffsets, 0),
			}
			sql := fmt.Sprintf("SELECT pg_try_advisory_lock(%d)", sid)
			conn.EXPECT().Select(gomock.Any(), sql).Do(func(s interface{}, sql string, args ...interface{}) {
				locked := s.(*[]bool)
				*locked = append(*locked, true)
			})
			err := hs.LockHistory()
			Expect(err).ToNot(HaveOccurred())

			sql = fmt.Sprintf("SELECT pg_advisory_unlock(%d)", sid)
			conn.EXPECT().Select(gomock.Any(), sql).Do(func(s interface{}, sql string, args ...interface{}) {
				unlocked := s.(*[]bool)
				*unlocked = append(*unlocked, true)
			})
			err = hs.UnlockHistory()
			Expect(err).ToNot(HaveOccurred())
		})
	})
})

func TestTransformPartitionOffsets(t *testing.T) {
	hs := &KafkaHistoryStore{}
	cases := []struct {
		targetOffsets      []tableOffsets
		sortedOffsets      []tableOffsets
		transformedOffsets map[int32][]int64
		err                error
	}{
		{
			[]tableOffsets{
				{map[int32]int64{0: 100, 1: 200, 2: 300}, "table1"},
				{map[int32]int64{0: 90, 1: 120, 2: 200}, "table2"}},
			[]tableOffsets{
				{map[int32]int64{0: 90, 1: 120, 2: 200}, "table2"},
				{map[int32]int64{0: 100, 1: 200, 2: 300}, "table1"}},
			map[int32][]int64{
				0: {90, 100},
				1: {120, 200},
				2: {200, 300},
			},
			nil,
		},
		{
			[]tableOffsets{
				{map[int32]int64{}, "table1"},
				{map[int32]int64{0: 90, 1: 120, 2: 200}, "table2"}},
			[]tableOffsets{
				{map[int32]int64{0: -1, 1: -1, 2: -1}, "table1"},
				{map[int32]int64{0: 90, 1: 120, 2: 200}, "table2"}},
			map[int32][]int64{
				0: {-1, 90},
				1: {-1, 120},
				2: {-1, 200},
			},
			nil,
		},
		{
			[]tableOffsets{
				{map[int32]int64{0: 100, 1: 200, 2: 300}, "table1"},
				{map[int32]int64{0: 90, 1: 220, 2: 200}, "table2"}},
			[]tableOffsets{
				{map[int32]int64{0: 90, 1: 220, 2: 200}, "table2"},
				{map[int32]int64{0: 100, 1: 200, 2: 300}, "table1"}},
			nil,
			errOffsetsDisordered,
		},
	}

	for i, c := range cases {
		err := hs.SetPartitionOffsets(c.targetOffsets)
		if !util.ErrMessageEqual(err, c.err) {
			t.Errorf("case %d: got : %+v != want: %+v\n", i, err, c.err)
		}
		if err != nil {
			continue
		}
		sorted := sortTargetOffsets(c.targetOffsets)
		if !checkTargetOffsets(c.sortedOffsets, sorted) {
			t.Errorf("case %d: got : %+v != want: %+v\n", i, sorted, c.sortedOffsets)
		}
		partOffs := hs.GetPartitionOffsets()
		if !checkPartOffsets(partOffs, c.transformedOffsets) {
			t.Errorf("case %d: got : %+v != want: %+v\n", i, partOffs, c.transformedOffsets)
		}
	}
}

func checkTargetOffsets(t1, t2 []tableOffsets) bool {
	if len(t1) != len(t2) {
		return false
	}
	for i, toff := range t1 {
		if t2[i].table != toff.table {
			return false
		}
		off1 := toff.offsets
		off2 := t2[i].offsets
		for part, off := range off1 {
			if off2[part] != off {
				return false
			}
		}
	}
	return true
}

func checkPartOffsets(t1, t2 map[int32][]int64) bool {
	if len(t1) != len(t2) {
		return false
	}
	for part, offs := range t1 {
		offs2 := t2[part]
		if len(offs) != len(offs2) {
			return false
		}
		for i, off := range offs {
			if offs2[i] != off {
				return false
			}
		}
	}
	return true
}
