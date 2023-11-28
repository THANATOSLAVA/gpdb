package rabbitmqload

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/server/loader/common"
)

var _ = Describe("stream offset history store test", func() {
	It("assertOffsetsAligned", func() {
		type to struct {
			table   string
			offsets map[string]int64
		}
		cases := []struct {
			tableOffsets []to
			expectedErr  bool
		}{
			{[]to{},
				false},
			{[]to{
				{table: "tb1", offsets: map[string]int64{
					"stream-0": 1,
					"stream-1": 2,
				}},
				{table: "tb2", offsets: map[string]int64{
					"stream-0": 1,
					"stream-1": 2,
				}},
			},
				false,
			},
			{[]to{
				{table: "tb1", offsets: map[string]int64{
					"stream-0": 1,
					"stream-1": 2,
				}},
				{table: "tb2", offsets: map[string]int64{
					"stream-0": 1,
					"stream-1": 3,
				}},
			},
				true,
			},
			{[]to{
				{table: "tb1", offsets: map[string]int64{
					"stream-0": 1,
					"stream-1": 2,
				}},
				{table: "tb2", offsets: map[string]int64{
					"stream-0": 1,
				}},
			},
				true,
			},
		}
		hs := NewRabbitMQHistoryStore(nil, nil)
		for _, c := range cases {
			var tableOffsets []common.TableOffsets
			for _, to := range c.tableOffsets {
				tableOffsets = append(tableOffsets, common.NewTableOffsets(to.offsets, to.table))
			}
			err := hs.assertOffsetsAligned(tableOffsets)
			if c.expectedErr {
				Expect(err).To(HaveOccurred())
			} else {
				Expect(err).NotTo(HaveOccurred())
			}
		}
	})
})
