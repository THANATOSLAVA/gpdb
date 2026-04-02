package postgres_test

import (
	"errors"
	"os"
	"os/user"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/testutils"

	"github.com/greenplum-db/gpdb/gpservice/pkg/postgres"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestRemoveSegmentPgHbaConf(t *testing.T) {
	testhelper.SetupTestLogger()

	cases := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name: "removes IP-based mirror replication entry",
			content: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	172.18.0.3	trust
host	replication	gpadmin	172.18.0.4	trust`,
			expected: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust`,
		},
		{
			name: "removes hostname-based mirror replication entry",
			content: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	sdw2	trust`,
			expected: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust`,
		},
		{
			name: "keeps localhost exclusion entries (samehost, 127.0.0.1/32, ::1/128, local)",
			content: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	127.0.0.1/32	trust
host	replication	gpadmin	::1/128	trust
host	replication	gpadmin	sdw2	trust`,
			expected: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	127.0.0.1/32	trust
host	replication	gpadmin	::1/128	trust`,
		},
		{
			name: "keeps bare 127.0.0.1 without CIDR suffix",
			content: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	127.0.0.1	trust
host	replication	gpadmin	sdw2	trust`,
			expected: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	127.0.0.1	trust`,
		},
		{
			name: "keeps 127.0.0.1 with non-/32 CIDR prefix",
			content: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	127.0.0.1/8	trust
host	replication	gpadmin	sdw2	trust`,
			expected: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	127.0.0.1/8	trust`,
		},
		{
			name: "keeps bare ::1 without CIDR suffix",
			content: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	::1	trust
host	replication	gpadmin	sdw2	trust`,
			expected: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	::1	trust`,
		},
		{
			name: "keeps localhost hostname",
			content: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	localhost	trust
host	replication	gpadmin	sdw2	trust`,
			expected: `local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	replication	gpadmin	localhost	trust`,
		},
		{
			name:     "no-op when no mirror replication entries present",
			content:  "local\treplication\tgpadmin\tident\nhost\treplication\tgpadmin\tsamehost\ttrust",
			expected: "local\treplication\tgpadmin\tident\nhost\treplication\tgpadmin\tsamehost\ttrust",
		},
		{
			name: "preserves comments and non-replication entries",
			content: `# pg_hba.conf
host	all	gpadmin	192.168.1.0/24	trust
host	replication	gpadmin	sdw2	trust`,
			expected: `# pg_hba.conf
host	all	gpadmin	192.168.1.0/24	trust`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dname, confPath := createTempConfFile(t, "pg_hba.conf", tc.content, 0644)
			defer func() { _ = os.RemoveAll(dname) }()

			err := postgres.RemoveSegmentPgHbaConf(dname)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			got, err := os.ReadFile(confPath)
			if err != nil {
				t.Fatalf("reading conf file: %v", err)
			}
			// Compare trimmed content ignoring trailing newline added by WriteLinesToFile.
			if strings.TrimRight(string(got), "\n") != tc.expected {
				t.Errorf("pg_hba.conf mismatch\ngot:\n%s\nwant:\n%s", string(got), tc.expected)
			}
		})
	}

	t.Run("returns error when pg_hba.conf is missing", func(t *testing.T) {
		dname, _ := createTempConfFile(t, "", "", 0644)
		defer func() { _ = os.RemoveAll(dname) }()

		err := postgres.RemoveSegmentPgHbaConf(dname)
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected ErrNotExist, got: %v", err)
		}
	})
}

func TestBuildPgHbaConf(t *testing.T) {
	testhelper.SetupTestLogger()

	cases := []struct {
		coordinator      bool
		coordinatorAddrs []string
		addrs            []string
		confContent      string
		expected         string
	}{
		{
			coordinator: true,
			addrs:       []string{"192.0.1.0/24", "2001:db8::/32"},
			confContent: ``,
			expected: `local	all	gpadmin	ident
local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	all	gpadmin	localhost	trust
host	all	gpadmin	192.0.1.0/24	trust
host	all	gpadmin	2001:db8::/32	trust`,
		},
		{
			coordinator: true,
			addrs:       []string{"cdw"},
			confContent: ``,
			expected: `local	all	gpadmin	ident
local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	all	gpadmin	localhost	trust
host	all	gpadmin	cdw	trust`,
		},
		{
			coordinator: true,
			addrs:       []string{"cdw"},
			confContent: `# foo
foobar
# bar`,
			expected: `# foo
# bar
local	all	gpadmin	ident
local	replication	gpadmin	ident
host	replication	gpadmin	samehost	trust
host	all	gpadmin	localhost	trust
host	all	gpadmin	cdw	trust`,
		},
		{
			coordinator:      false,
			coordinatorAddrs: []string{"192.0.0.0/24"},
			addrs:            []string{"192.0.1.0/24", "2001:db8::/32"},
			confContent:      ``,
			expected: `host	all	all	192.0.0.0/24	trust
host	all	gpadmin	192.0.1.0/24	trust
host	all	gpadmin	2001:db8::/32	trust`,
		},
		{
			coordinator:      false,
			coordinatorAddrs: []string{"cdw"},
			addrs:            []string{"sdw"},
			confContent:      ``,
			expected: `host	all	all	cdw	trust
host	all	gpadmin	sdw	trust`,
		},
		{
			coordinator:      false,
			coordinatorAddrs: []string{"cdw"},
			addrs:            []string{"sdw"},
			confContent: `# foo
foobar
# bar`,
			expected: `# foo
foobar
# bar
host	all	all	cdw	trust
host	all	gpadmin	sdw	trust`,
		},
		{ // removes duplicate entries ignoring the comments
			coordinator:      false,
			coordinatorAddrs: []string{"cdw"},
			addrs:            []string{"sdw"},
			confContent: `# foo
# foo
      host all all cdw trust
host	all	gpadmin	sdw	trust
host	all	gpadmin	sdw	trust`,
			expected: `# foo
# foo
host	all	all	cdw	trust
host	all	gpadmin	sdw	trust`,
		},
	}

	for _, tc := range cases {
		t.Run("correctly builds the pg_hba.conf file", func(t *testing.T) {
			dname, confPath := createTempConfFile(t, "pg_hba.conf", tc.confContent, 0644)
			defer func() { _ = os.RemoveAll(dname) }()

			utils.System.CurrentUser = func() (*user.User, error) {
				return &user.User{Username: "gpadmin"}, nil
			}
			defer utils.ResetSystemFunctions()

			var err error
			if tc.coordinator {
				err = postgres.BuildCoordinatorPgHbaConf(dname, tc.addrs)
			} else {
				err = postgres.UpdateSegmentPgHbaConf(dname, tc.addrs, false, tc.coordinatorAddrs...)
			}

			if err != nil {
				t.Fatalf("unexpected error: %#v", err)
			}

			testutils.AssertFileContents(t, confPath, tc.expected)
		})
	}

	failureCases := []struct {
		coordinator bool
	}{
		{
			coordinator: true,
		},
		{
			coordinator: false,
		},
	}

	for _, tc := range failureCases {
		t.Run("errors out when there is no file present", func(t *testing.T) {
			dname, _ := createTempConfFile(t, "", "", 0644)
			defer func() { _ = os.RemoveAll(dname) }()

			var err error
			expectedErr := os.ErrNotExist
			if tc.coordinator {
				err = postgres.BuildCoordinatorPgHbaConf(dname, []string{"cdw"})
			} else {
				err = postgres.UpdateSegmentPgHbaConf(dname, []string{"sdw"}, false)
			}

			if !errors.Is(err, expectedErr) {
				t.Fatalf("got %#v, want %#v", err, expectedErr)
			}
		})

		t.Run("errors out when not able to get the current user", func(t *testing.T) {
			dname, _ := createTempConfFile(t, "pg_hba.conf", "", 0644)
			defer func() { _ = os.RemoveAll(dname) }()

			expectedErr := errors.New("error")
			utils.System.CurrentUser = func() (*user.User, error) {
				return nil, expectedErr
			}
			defer utils.ResetSystemFunctions()

			var err error
			if tc.coordinator {
				err = postgres.BuildCoordinatorPgHbaConf(dname, []string{"cdw"})
			} else {
				err = postgres.UpdateSegmentPgHbaConf(dname, []string{"sdw"}, false)
			}

			if !errors.Is(err, expectedErr) {
				t.Fatalf("got %#v, want %#v", err, expectedErr)
			}
		})

		t.Run("errors out when fails to update the conf file", func(t *testing.T) {
			dname, _ := createTempConfFile(t, "pg_hba.conf", "", 0644)
			defer func() { _ = os.RemoveAll(dname) }()

			expectedErr := errors.New("error")
			utils.System.Create = func(name string) (*os.File, error) {
				return nil, expectedErr
			}
			defer utils.ResetSystemFunctions()

			var err error
			if tc.coordinator {
				err = postgres.BuildCoordinatorPgHbaConf(dname, []string{"cdw"})
			} else {
				err = postgres.UpdateSegmentPgHbaConf(dname, []string{"sdw"}, false)
			}

			if !errors.Is(err, expectedErr) {
				t.Fatalf("got %#v, want %#v", err, expectedErr)
			}
		})
	}
}
