package greenplum

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/postgres"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

func GetPostgresGpVersion(gpHome string) (string, error) {
	pgGpVersionCmd := &postgres.Postgres{GpVersion: true}
	out, err := utils.RunGpCommand(pgGpVersionCmd, gpHome)
	if err != nil {
		return "", fmt.Errorf("fetching postgres gp-version: %w", err)
	}

	return strings.TrimSpace(out.String()), nil
}

func GetDefaultLogDir() (string, error) {
	gpBaseDir, err := utils.System.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get GPDB base directory: %w", err)
	}

	return filepath.Join(gpBaseDir, constants.GPDBDefaultLogDirPath), err
}

// GetCoordinatorConn creates a connection object for the coordinator segment
// given only its data directory. This function is expected to be called on the
// coordinator host only. By default it creates a non utility mode connection
// and uses the 'template1' database if no database is provided
func GetCoordinatorConn(ctx context.Context, datadir, dbname string, utility ...bool) (*utils.DBConnWithContext, error) {
	value, err := postgres.GetConfigValue(datadir, "port")
	if err != nil {
		return nil, err
	}

	port, err := strconv.Atoi(value)
	if err != nil {
		return nil, err
	}

	if dbname == "" {
		dbname = constants.DefaultDatabase
	}
	conn := utils.NewDBConnWithContext(ctx, dbname)
	conn.DB.Port = port

	err = conn.DB.Connect(1, utility...)
	if err != nil {
		return nil, err
	}

	return &conn, nil
}

func TriggerFtsProbe(coordinatorDataDir string) error {
	conn, err := GetCoordinatorConn(context.Background(), coordinatorDataDir, "")
	if err != nil {
		return err
	}
	defer conn.DB.Close()

	query := "SELECT gp_request_fts_probe_scan()"
	_, err = conn.DB.Exec(query)
	gplog.Debug("Executing query %q", query)
	if err != nil {
		return fmt.Errorf("triggering FTS probe: %w", err)
	}

	return nil
}

func GetConfigDir() (string, error) {
	baseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(baseDir, constants.GPDBConfigDirName), nil
}

func GetBaseDir() (string, error) {
	var baseDir string
	var err error

	value, ok := os.LookupEnv(constants.GPDBBaseHomeEnv)
	if !ok {
		baseDir, err = utils.System.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get GPDB base directory: %w", err)
		}
	} else {
		baseDir = strings.TrimSpace(value)
		if value == "" {
			return "", fmt.Errorf("value for GREENPLUM_BASE_HOME environment variable cannot be empty")
		}
	}

	return filepath.Join(baseDir, fmt.Sprintf("greenplum-%d", constants.GPDBMajorVersion)), nil
}

func GetUtilsDir() (string, error) {
	gpBaseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(gpBaseDir, constants.GPDBUtilsDirName), nil
}

func SetupBaseDir() error {
	errPrefix := "initialising GPDB base directory"

	gpUtilsDir, err := GetUtilsDir()
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	err = os.MkdirAll(gpUtilsDir, 0755)
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	gpConfigDir, err := GetConfigDir()
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	err = os.MkdirAll(gpConfigDir, 0755)
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	return nil
}

func GetClusterCleanupFilepath() (string, error) {
	gpUtilsDir, err := GetUtilsDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(gpUtilsDir, constants.GpctlInitCleanupFile), nil
}
