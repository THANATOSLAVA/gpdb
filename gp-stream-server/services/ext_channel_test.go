package services

import (
	"context"
	"errors"
	"testing"

	"github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/stretchr/testify/assert"
)

func TestNewExtChannel(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	err := errors.New("create gpss extension")
	mockdb := mock.NewMockGPDBConnection(ctrl)
	mockdb.EXPECT().CreateExtension(extensionGpss).Return(err)
	echan, got := NewExtChannel(mockdb)
	assert.Equal(t, err, got)
	assert.Nil(t, echan)
	mockdb.EXPECT().CreateExtension(extensionGpss).Return(nil)
	echan1, got1 := NewExtChannel(mockdb)
	assert.Nil(t, got1)
	assert.NotNil(t, echan1)
}

var ctx = context.Background()

func TestCreateExternalTable(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockdb := mock.NewMockGPDBConnection(ctrl)
	echan := &ExtChannel{dbconn: mockdb}
	req := gpss.ExtChannelRequest{
		TargetTable: "t1",
		ExtTable:    "ext1",
		Location:    "location",
		Format:      "format",
	}

	err0 := errors.New("drop external table")
	mockdb.EXPECT().Exec(getDropExtTableSQL(req)).Return(nil, err0)
	got := echan.CreateExternalTable(ctx, req)
	assert.Equal(t, err0, got)

	err1 := errors.New("create external table")
	mockdb.EXPECT().Exec(getDropExtTableSQL(req)).Return(nil, nil)
	mockdb.EXPECT().Exec(getCreateExtTableSQL(req)).Return(nil, err1)
	got = echan.CreateExternalTable(ctx, req)
	assert.Equal(t, err1, got)

	mockdb.EXPECT().Exec(getDropExtTableSQL(req)).Return(nil, nil)
	mockdb.EXPECT().Exec(getCreateExtTableSQL(req)).Return(nil, nil)
	got = echan.CreateExternalTable(ctx, req)
	assert.NoError(t, got)
}

func TestInsertFromExternalTable(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockdb := mock.NewMockGPDBConnection(ctrl)
	echan := &ExtChannel{dbconn: mockdb}
	req := gpss.ExtChannelRequest{
		TargetTable: "t1",
		ExtTable:    "ext1",
		Location:    "location",
		Format:      "format",
	}
	err0 := errors.New("insert from external table")
	mockdb.EXPECT().Exec(getInsertSQL(req)).Return(nil, err0)
	got := echan.InsertFromExternalTable(ctx, req)
	assert.Equal(t, err0, got)
}
