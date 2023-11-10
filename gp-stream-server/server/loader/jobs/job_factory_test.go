package jobs

import (
	"context"
	"github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestUnshadow(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	ins := mock.NewMockIntelligenceService(ctrl)
	ctx := context.Background()
	cases := []struct {
		key  string
		text string
		hash string
		err  error
	}{
		{"k", "", "", errHashInShadowIsEmpty},
		{"k", "v", "hash", nil},
	}
	for _, c := range cases {
		kt := gpss.NewKeyText(c.key, c.text)
		ins.EXPECT().Decrypt(ctx, kt).Return(c.hash, c.err).AnyTimes()
		got, err := unshadow(ctx, kt, &builder{intelligence: ins})
		assert.Equal(t, c.err, err)
		assert.Equal(t, c.hash, got)
	}
}
