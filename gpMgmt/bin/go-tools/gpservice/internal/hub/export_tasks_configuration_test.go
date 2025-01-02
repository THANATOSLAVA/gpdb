package hub_test

import (
	"context"
	"errors"

	"github.com/greenplum-db/gpdb/gpservice/internal/hub"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"

	"strings"
	"testing"
)

func TestExportTasks(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	t.Run("Should error out properly when read tasks configuration fails", func(t *testing.T) {
		expectedErr := errors.New("some read error")
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		_, err := hubServer.ExportTasks(context.Background(), nil)
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "failed to read task configuration file "
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Fatalf("got %v, want prefix %s", err, expectedErrPrefix)
		}
	})

	t.Run("Should export tasks configuration", func(t *testing.T) {
		expectedMsg := "-task: configuration in yaml \n format:string"
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return []byte(expectedMsg), nil
		}
		defer utils.ResetSystemFunctions()

		reply, err := hubServer.ExportTasks(context.Background(), nil)
		if err != nil || !strings.Contains(reply.TaskConfigInYaml, expectedMsg) {
			t.Fatalf("expected no error:`%s`, got error:`%s`", expectedMsg, err)
		}
	})
}
