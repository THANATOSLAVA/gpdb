package controller

import (
	"testing"

	"context"

	gomock "github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/services"
)

func TestShadow(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockIs := mock.NewMockIntelligenceService(ctrl)
	var ctx, password = context.Background(), "I am  password"
	var ciphertext = "I am ciphertext"
	mockIs.EXPECT().Encrypt(gomock.Any(), gomock.Any()).Return(ciphertext, nil)
	logOption := &services.LoggerOption{ProgramName: gpss.ProgramNameGpssTest}
	l, _ := services.NewLogger(logOption)
	gpss.InitGlobalLogger(l)
	sc, _ := NewServerController(&Options{
		Conf:          common.NewConfig(),
		Intelligencer: mockIs,
		Collector:     services.NewPseudoJobCollector(),
		JobStore:      services.NewPseudoJobStore(),
	})
	got, err := sc.Shadow(ctx, password)
	if err != nil {
		t.Error(err)
	}
	if got != ciphertext {
		t.Errorf("got %v, want %v", got, ciphertext)
	}
}

func TestCredentialCheck(t *testing.T) {
	var ctx = context.Background()
	cliUserName := "testAuth"
	cliPwd := "authPwd"
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockIs := mock.NewMockIntelligenceService(ctrl)
	mockIs.EXPECT().Decrypt(gomock.Any(), gomock.Any()).Return(cliPwd, nil)
	conf := &common.Config{}
	auth := &common.Authentication{
		Username: cliUserName,
		Password: cliPwd,
	}
	conf.Auth = auth
	err := CredentialCheck(conf, ctx, mockIs, cliUserName, cliPwd)
	if err != nil {
		t.Error(err)
	}
}

func TestStartAndClear(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockIs := mock.NewMockIntelligenceService(ctrl)
	logOption := &services.LoggerOption{ProgramName: gpss.ProgramNameGpssTest}
	l, _ := services.NewLogger(logOption)
	gpss.InitGlobalLogger(l)
	sc, _ := NewServerController(&Options{
		Conf:          common.NewConfig(),
		Intelligencer: mockIs,
		Collector:     services.NewPseudoJobCollector(),
		JobStore:      services.NewPseudoJobStore(),
	})
	_, err1 := sc.startGpfdistServer()
	if err1 != nil {
		t.Error(err1)
	}
	_, err2 := sc.GetGpkafkaServerWithGpfdistRunning()
	if err2 != nil {
		t.Error(err2)
	}
	var ctx = context.Background()
	sc.clearJobStore(ctx)
}
