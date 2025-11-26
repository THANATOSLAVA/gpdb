package cli

import (
	"testing"

	"github.com/pivotal/gp-stream-server/common"
)

func TestUpdateGpssAddress(t *testing.T) {
	cases := []struct {
		cliHost  string
		cliPort  string
		cnfHost  string
		cnfPort  int32
		wantHost string
		wantPort string
	}{
		{defaultGpssHost, defaultGpssPort, "", 0, defaultGpssHost, defaultGpssPort},
		{defaultGpssHost, defaultGpssPort, "", 5060, defaultGpssHost, "5060"},
		{defaultGpssHost, defaultGpssPort, "localhost", 0, "localhost", defaultGpssPort},
		{defaultGpssHost, "6000", "", 5060, defaultGpssHost, "6000"},
		{"sdw", defaultGpssPort, "localhost", 0, "sdw", defaultGpssPort},
		{"sdw", "6000", "", 0, "sdw", "6000"},
		{"sdw", "6000", "localhost", 5060, "sdw", "6000"},
	}

	conf := &common.Config{
		ListenAddress: common.ListenConfig{},
	}
	initDefaultGpsscliLogger()
	for i, c := range cases {
		gpssHost = c.cliHost
		gpssPort = c.cliPort
		conf.ListenAddress.Host = c.cnfHost
		conf.ListenAddress.Port = c.cnfPort
		updateGpssAddress(conf)
		if gpssHost != c.wantHost || gpssPort != c.wantPort {
			t.Errorf("got: %s:%s != want: %s:%s, in case[%v]: %v\n", gpssHost, gpssPort, c.wantHost, c.wantPort, i, c)
		}
	}
}
