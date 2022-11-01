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

func TestFilter(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		// not match
		{``, ``},
		{` u:abc, `, ` u:abc, `},
		{`password: "abc`, `password: "abc`},
		{`password: abc`, `password: abc`},
		{`password: abc"`, `password: abc"`},

		// match
		{`password:"abc"`, `password: "*"`},
		{`PASSWORD:"abc"`, `PASSWORD: "*"`},
		{`Password:"abc"`, `Password: "*"`},
		{`PassWORD:"abc"`, `PassWORD: "*"`},
		{`"password":"abc"`, `password: "*"`},
		{`password: "abc"`, `password: "*"`},
		{`password  : "abc"`, `password: "*"`},
		{`password:     "abc"`, `password: "*"`},
		{`"password":"abc" middle password:"bcd"`, `password: "*" middle password: "*"`},
		{`password:"abc" something else"`, `password: "*" something else"`},
		{`user: xmen "password":"abc"`, `user: xmen password: "*"`},
		{`user: xmen "password":"abc" sth`, `user: xmen password: "*" sth`},
		{`user: "xmen" password":"abc" sth`, `user: "xmen" password: "*" sth`},
		{`user: "xmen" "password:"abc" sth`, `user: "xmen" password: "*" sth`},
		{`"user:"testpass" Password:"test123" database:"testdb" > source:<topic"`, `"user:"testpass" Password: "*" database:"testdb" > source:<topic"`},
	}
	for _, c := range cases {
		got := filter(c.input)
		if got != c.want {
			t.Errorf("filter(%v) got %v != want %v", c.input, got, c.want)
		}
	}
}

func TestContainShadow(t *testing.T) {
	cases := []struct {
		input string
		want  int
	}{
		{`abcdefg`, -1},
		{`123shadow:`, 3},
		{`123Shadow:`, 3},
		{`123SHADOW:`, 3},
	}
	for _, c := range cases {
		got := containShadow(c.input)
		if got != c.want {
			t.Errorf("containShadow(%v) got %v != want %v", c.input, got, c.want)
		}
	}
}

func TestReplaceShadow(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{`abcdefg`, `abcdefg`},
		{`SHADOW:BIRLOID3HRIHH6I4BLWOQ7H7VA\""\nHOST`, `SHADOW:*****\"\nHOST`},
		{`shadow:BIRLOID3HRIHH6I4BLWOQ7H7VA\""\nhost`, `shadow:*****\"\nhost`},
		{`123SHADOW:BIRLOID3HRIHH6I4BLWOQ7H7VA\""\nHOST456`, `123SHADOW:*****\"\nHOST456`},
		{`123shadow:BIRLOID3HRIHH6I4BLWOQ7H7VA\""\nhost456`, `123shadow:*****\"\nhost456`},
	}
	for _, c := range cases {
		got := replaceShadow(c.input)
		if got != c.want {
			t.Errorf("replaceShadow(%v) got %v != want %v", c.input, got, c.want)
		}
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
