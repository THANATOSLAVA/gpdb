---
title: Greenplum Decision Support Benchmark 
---

The Greenplum Decision Support Benchmark (GPDSB) is based on the industry-standard TPC-DS benchmark, tailored specifically for use with Greenplum Database. GPDSB provides a representative workload for evaluating performance in a massively parallel processing (MPP) environment. It includes schema definitions, data generation tools, and a suite of complex SQL queries optimized for Greenplum's distributed architecture. This benchmark enables users to simulate real-world analytics scenarios and measure query performance, scalability, and optimization strategies within Greenplum.

This section describes how to set up and use GPDSB for evaluating performance on a Greenplum Database cluster.

## Supported Platforms

- GPDSB supports all versions of Greenplum Database 6 and 7.
- GPDSB supports the same operating systems as supported by the respective Greenplum Database version.

## Prerequisites

Before you begin, ensure that the following prerequisites are met:

- A running Greenplum Database with `${ADMIN_USER}` access (default: `gpadmin`)
- `${PGDATABASE}` database created (default: `gpadmin`)
- Root access on the coordinator host (`mdw`) for installing the GPDSB rpm
- SSH connectivity between `mdw` and segment hosts (`sdw1..n`)
- On each segment host (`sdw1..n`), configure the `~/.bashrc` file for the `${ADMIN_USER}` account so that it sources `greenplum_path.sh`. For example:

  ```shell
  source /usr/local/greenplum-db/greenplum_path.sh
  ```

  Use the path that matches your Greenplum installation on that host. GPDSB starts `gpfdist` on segment nodes over SSH. If `greenplum_path.sh` is not sourced, `gpfdist` might not be on `PATH`, and you might see an error such as `Unable to start gpfdist`.
- If using a user other than `gpadmin`, ensure `${ADMIN_USER}` has equivalent privileges:
  - Access to the `gpdata` directory and subdirectories on each host
  - `${ADMIN_USER}` database is created
  - Proper authentication in `pg_hba.conf`

> **Note** All examples use the standard Greenplum host naming convention: `mdw` for the coordinator host and `sdw1..n` for the segment hosts.

## Download and Install

1. 1. Visit the [Greenplum Decision Support Benchmark](https://support.broadcom.com/group/ecx/productdownloads?subfamily=VMware%20Tanzu%20Greenplum%20Decision%20Support%20Benchmark&freeDownloads=true) and download the rpm to the `mdw` host.

2. Install the rpm on the `mdw` host.

    ```shell
    yum install ./gpdsb-1.0.0-1.x86_64.rpm
    ```

3. Change ownership — The `${ADMIN_USER}` (default: `gpadmin`) must have read and write permissions on the installation directory.

    ```shell
    chown -R gpadmin:gpadmin /opt/GPDSB
    ```

## Usage

To run the benchmark, log in as `${ADMIN_USER}` on `mdw`:

```shell
ssh ${ADMIN_USER}@mdw
cd /opt/GPDSB
./tpcds.sh
```

## Environment Options

GPDSB uses several environment variables for setup and execution. These are typically set in the `gpdsb_variables.sh` file.

```shell
# environment options
ADMIN_USER="gpadmin"
```

- **ADMIN_USER:** Default is `gpadmin`. This is the default database administrator account and must be accessible on all coordinator and segment hosts (`mdw`, `sdw1..n`).

  > **Note:** Benchmark-related files for each segment node are located in the segment's `${PGDATA}/dsbenchmark` directory. If there is not enough space in this directory, you can create a symbolic link to a drive location with sufficient space.

  In most cases, the default values are sufficient.

## PSQL Environment Options

GPDSB uses the `psql` command, which relies on `libpq` environment variables for database connections. You can override these defaults as needed:

```shell
export PGPORT="6543"
export PGOPTIONS=""
export PGDATABASE="${ADMIN_USER}"
```

For more information about PostgreSQL environment variables, see the [PostgreSQL documentation](https://www.postgresql.org/docs/current/libpq-envars.html).

`psql` and `libpq` use these environment variables to set connection parameters if not specified directly in the command.

## Benchmark Options

GPDSB is controlled by several environment variables, which can be set in the `gpdsb_variables.sh` file before running the benchmark script.

### Benchmark Control Variables

| Variable            | Default | Description |
|---------------------|---------|-------------|
| `GEN_DATA_SCALE`    | 1       | Scale factor for data generation 1 = 1GB |
| `MULTI_USER_COUNT`  | 2       | Number of concurrent user streams (CU) for throughput run. |
| `RNGSEED`           | 1       | Random seed for deterministic data and queries. Change to generate a different distribution. |
| `HEAP_ONLY`         | false   | If false, uses append-optimized tables. If true, uses heap tables. |

> **Note** For a standard and common evaluation, set `GEN_DATA_SCALE=3000` and `MULTI_USER_COUNT=5` for a 3TB, 5-concurrent-user run.

### Configuration Options

The variables below determine which benchmark steps are executed. Configure them in your `gpdsb_variables.sh` file:


```shell
# environment options
ADMIN_USER=`whoami`
BENCH_ROLE="dsbench"
PGOPTIONS=""
PGDATABASE=`whoami`

# benchmark options
GEN_DATA_SCALE="1"
MULTI_USER_COUNT="2"
RNGSEED="1"
HEAP_ONLY="false"

# step options
RUN_COMPILE_TPCDS="true"
RUN_GEN_DATA="true"
RUN_INIT="true"
RUN_DDL="true"
RUN_LOAD="true"
RUN_SQL="true"
RUN_SINGLE_USER_REPORTS="true"
RUN_MULTI_USER="true"
RUN_MULTI_USER_REPORTS="true"
RUN_SCORE="true"

# misc options
SINGLE_USER_ITERATIONS="1"
EXPLAIN_ANALYZE="false"
RANDOM_DISTRIBUTION="false"
```

| Variable                   | Default | Description |
|----------------------------|---------|-------------|
| `RUN_COMPILE_TPCDS`        | true    | Compile the dsdgen and dsqgen binaries. Set to false for reruns if already compiled. |
| `RUN_GEN_DATA`             | true    | Generate flat files for the benchmark using dsdgen. Files are generated in parallel on all segment nodes and stored under `${PGDATA}/dsbenchmark`. Set to false for reruns if data already exists. |
| `RUN_INIT`                 | true    | Set up Greenplum GUCs and remember segment configurations. Only required if the cluster is reconfigured. Set to false for reruns if configuration is unchanged. |
| `RUN_DDL`                  | true    | Recreate all schemas and tables (including external tables for loading). Set to false to keep existing data and rerun queries only. |
| `RUN_LOAD`                 | true    | Load data from flat files into tables and compute statistics. Set to false to skip reloading if data is already loaded. |
| `RUN_SQL`                  | true    | Run the power test of the benchmark. |
| `RUN_SINGLE_USER_REPORTS`  | true    | Upload single-user results to `${PGDATABASE}` under the `tpcds_reports` schema. Required for the `RUN_SCORE` step. |
| `RUN_MULTI_USER`           | true    | Run the throughput (multi-user) test. dsqgen will generate multiple query streams and sample the database for filters. |
| `RUN_MULTI_USER_REPORTS`   | true    | Upload multi-user results to `${PGDATABASE}` under the `tpcds_reports` schema. |
| `RUN_SCORE`                | true    | Query results from `tpcds_reports` and compute the QphDS score based on the benchmark standard. |

> **Note** The benchmark will only run steps explicitly set to `true` in `gpdsb_variables.sh`. If a required step is set to `false` but has never been executed, the script will abort when it cannot find necessary data or database objects.

### Miscellaneous Options

The following variables provide additional control over the benchmark run. These are optional and can be set in your `gpdsb_variables.sh` file:

| Variable                | Default | Description |
|-------------------------|---------|-------------|
| `EXPLAIN_ANALYZE`       | false   | If true, queries are executed with EXPLAIN ANALYZE to show the query plan, cost, and memory usage. For debugging only; will disturb benchmark results. |
| `RANDOM_DISTRIBUTION`   | false   | If true, fact tables are distributed randomly instead of using a pre-defined distribution column. |
| `SINGLE_USER_ITERATIONS`| 1       | Number of times the power test will run. The fastest elapsed time is used for scoring. Useful for ensuring a warm run environment. |

### Storage Options

Table storage is defined in the `functions.sh` script and is configured for optimal performance based on the scale of the benchmark. The `get_version()` function determines the storage options for each table class:

| Storage Class   | Tables                                             | Description                       |
|-----------------|----------------------------------------------------|-----------------------------------|
| SMALL_STORAGE   | All dimension tables                               | Used for all dimension tables      |
| MEDIUM_STORAGE  | `catalog_returns`, `store_returns`                 | Used for medium-sized fact tables |
| LARGE_STORAGE   | `catalog_sales`, `inventory`, `store_sales`, `web_sales` | Used for largest fact tables      |


For best practices to configure Greenplum Database before running benchmarks, see the [Greenplum Best Practices Guide](../best_practices/intro.html).

