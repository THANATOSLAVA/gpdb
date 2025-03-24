/*
 * An option to enable explicit query pipelining mode was introduced to libpq in PG14.
 * Since GP6 does not support this mode, we need to implement it in the test suite.
 * We manually construct the extended query protocol messages to simulate
 * the pipelining mode by sending multiple P/B/D/E messages before an S message
 */

#include <stdio.h>
#include "c.h"
#include "libpq-int.h"  // Include internal libpq headers
#include "postgres_fe.h"

bool failed = false;

static void exit_nicely(PGconn *conn);

/* PQexecFinish borrowed from fe-exec.c */
static PGresult *
PQexecFinish(PGconn *conn)
{
	PGresult   *result;
	PGresult   *lastResult;

	lastResult = NULL;
	while ((result = PQgetResult(conn)) != NULL)
	{
		if (lastResult)
		{
			if (lastResult->resultStatus == PGRES_FATAL_ERROR &&
				result->resultStatus == PGRES_FATAL_ERROR)
			{
				pqCatenateResultError(lastResult, result->errMsg);
				PQclear(result);
				result = lastResult;

				/*
				 * Make sure PQerrorMessage agrees with concatenated result
				 */
				resetPQExpBuffer(&conn->errorMessage);
				appendPQExpBufferStr(&conn->errorMessage, result->errMsg);
			}
			else
				PQclear(lastResult);
		}
		lastResult = result;
		if (conn->status == CONNECTION_BAD)
			break;
	}

	return lastResult;
}

static void
Parse(PGconn *conn, const char *command)
{
	pqPutMsgStart('P', false, conn);
	pqPuts("", conn);
	pqPuts(command, conn);
	pqPutInt(0, 2, conn);
	pqPutMsgEnd(conn);
}

static void
Bind(PGconn *conn)
{
	pqPutMsgStart('B', false, conn);
	pqPuts("", conn);
	pqPuts("", conn); // stmtName
	pqPutInt(0, 2, conn); // nParams
	pqPutInt(0, 2, conn);
	pqPutInt(1, 2, conn);
	pqPutInt(0,2,conn);
	pqPutMsgEnd(conn);
}

static void
Describe(PGconn *conn)
{
	pqPutMsgStart('D', false, conn);
	pqPutc('P', conn);
	pqPuts("", conn);
	pqPutMsgEnd(conn);
}

static void
Execute(PGconn *conn)
{
	pqPutMsgStart('E', false, conn);
	pqPuts("", conn);
	pqPutInt(0, 4, conn);
	pqPutMsgEnd(conn);
}

static void
Sync(PGconn *conn)
{
	pqPutMsgStart('S', false, conn);
	pqPutMsgEnd(conn);
}

static int
ExecExtendedQuery(PGconn *conn, const char *command, bool sync)
{
	PQsendQueryStart(conn);

	Parse(conn, command);
	Bind(conn);
	Describe(conn);
	Execute(conn);
	if (sync)
		Sync(conn);

	conn->queryclass = PGQUERY_EXTENDED;
	conn->last_query = strdup(command);

	if (pqFlush(conn) < 0)
	{
		fprintf(stderr, "Failed to send query: %s\n", PQerrorMessage(conn));
		return 0;
	}

	conn->asyncStatus = PGASYNC_BUSY;

	return 1;

}

static void
TestSetup(PGconn *conn)
{
	PGresult   *res;

	if (PQstatus(conn) != CONNECTION_OK)
	{
		exit_nicely(conn);
	}

	PQexec(conn, "CREATE EXTENSION gp_check_functions");
	PQexec(conn, "DROP ROLE role_pipelining_test");
	PQexec(conn, "DROP RESOURCE GROUP rg_pipelining_test");

	res = PQexec(conn, "CREATE RESOURCE GROUP rg_pipelining_test with (cpu_rate_limit=10)");
	if (PQresultStatus(res) != PGRES_COMMAND_OK)
	{
		printf("CREATE RESOURCE GROUP rg_pipelining_test failed: %s", PQresultErrorMessage(res));
		exit_nicely(conn);
	}
	res = PQexec(conn, "CREATE ROLE role_pipelining_test RESOURCE GROUP rg_pipelining_test");
	if (PQresultStatus(res) != PGRES_COMMAND_OK)
	{
		printf("CREATE ROLE role_pipelining_test failed: %s", PQresultErrorMessage(res));
		exit_nicely(conn);
	}

	}

	static void
	TestTeardown(PGconn *conn)
	{

	if (PQstatus(conn) != CONNECTION_OK)
	{
		exit_nicely(conn);
	}

	PQexec(conn, "DROP ROLE role_pipelining_test");
	PQexec(conn, "DROP RESOURCE GROUP rg_pipelining_test");
	PQexec(conn, "DROP EXTENSION gp_check_functions");

	PQfinish(conn);
}

static void
CheckBypassStatus(PGconn *conn, const char* testName, int expected)
{
	int actual = 0;
	PQExpBuffer query = createPQExpBuffer();

	appendPQExpBuffer(query, "select application_name, rsgname, left(query,32) as query "
						"from pg_stat_activity a "
						"join __gp_resgroup_get_bypassed_sessions() b on a.sess_id = b.sess_id "
						"where application_name = '%s'", testName);

	PGresult *res = PQexec(conn, query->data);

	if (PQresultStatus(res) != PGRES_TUPLES_OK)
	{
		printf("%s", PQresultErrorMessage(res));
		exit_nicely(conn);
	}

	actual = PQntuples(res);
	if (actual != expected)
	{
		printf("%s test failed: expected %d bypassed queries but got %d\n", testName, expected, actual);
		failed = true;
	}
	else
		printf("%s bypass check ok\n", testName);

	destroyPQExpBuffer(query);
	PQclear(res);

}

static void
CheckReportedResgroup(PGconn *conn, const char* testName, const char* expected)
{
	int i_rsgname;
	int i_query;
	int ntups;
	char *application_name;
	char *rsgname;
	char *query_string;
	PQExpBuffer query = createPQExpBuffer();

	appendPQExpBuffer(query, "select rsgname, left(query,32) as query "
						"from pg_stat_activity a "
						"where application_name = '%s'", testName, expected);

	PGresult *res = PQexec(conn, query->data);

	if (PQresultStatus(res) != PGRES_TUPLES_OK)
	{
		printf("%s", PQresultErrorMessage(res));
		destroyPQExpBuffer(query);
		PQclear(res);
		failed = true;
		return;
	}

	ntups = PQntuples(res);

	if (ntups != 1)
	{
		printf("expected rg result for %s but got none\n", testName);
		destroyPQExpBuffer(query);
		PQclear(res);
		failed = true;
		return; 
	}

	i_rsgname = PQfnumber(res, "rsgname");
	i_query = PQfnumber(res, "query");

	for (int i = 0; i < ntups; i++)
	{
		rsgname = pg_strdup(PQgetvalue(res, i, i_rsgname));
		query_string = pg_strdup(PQgetvalue(res, i, i_query));
		if (pg_strcasecmp(rsgname, expected) != 0)
		{
			printf("%s test failed: expected rsgname %s but got %s\n\n", testName, expected, rsgname);
			destroyPQExpBuffer(query);
			PQclear(res);
			failed = true;
			return;
		}
	}

	printf("%s test reported rg check ok\n\n", testName);
}

static void
TestSetRole(const char* conninfo)
{
	PGconn     *pipelineConn, *resultConn;
	PGresult   *res;

	pipelineConn = PQconnectdb(conninfo);

	if (PQstatus(pipelineConn) != CONNECTION_OK)
	{
		exit_nicely(pipelineConn);
	}

	resultConn = PQconnectdb(conninfo);

	if (PQstatus(resultConn) != CONNECTION_OK)
	{
		exit_nicely(resultConn);
	}

	ExecExtendedQuery(pipelineConn, "set role = 'role_pipelining_test'", false);
	ExecExtendedQuery(pipelineConn, "set application_name='set_role'", false);
	ExecExtendedQuery(pipelineConn, "select pg_sleep(3)", true);

	pg_usleep(1000000L);	/* wait 1s */

	CheckBypassStatus(resultConn, "set_role", 0);
	CheckReportedResgroup(resultConn, "set_role", "rg_pipelining_test");

	PQexec(resultConn, "SELECT pg_terminate_backend(pid) from pg_stat_activity where application_name = 'set_role'");
	PQfinish(resultConn);
	PQfinish(pipelineConn);
}

static void
TestSuperuserSet(const char* conninfo)
{
	PGconn     *pipelineConn, *resultConn;
	PGresult   *res;

	pipelineConn = PQconnectdb(conninfo);

	if (PQstatus(pipelineConn) != CONNECTION_OK)
	{
		exit_nicely(pipelineConn);
	}

	resultConn = PQconnectdb(conninfo);

	if (PQstatus(resultConn) != CONNECTION_OK)
	{
		exit_nicely(resultConn);
	}

	ExecExtendedQuery(pipelineConn, "set application_name='superuser_set'", false);
	ExecExtendedQuery(pipelineConn, "select pg_sleep(3)", true);

	pg_usleep(1000000L);	/* wait 1s */

	CheckBypassStatus(resultConn, "superuser_set", 0);
	CheckReportedResgroup(resultConn, "superuser_set", "admin_group");
	PQexec(resultConn, "SELECT pg_terminate_backend(pid) from pg_stat_activity where application_name = 'superuser_set'");
	PQfinish(resultConn);
	PQfinish(pipelineConn);

}

static void
TestBypassGUC(const char* conninfo)
{
	PGconn     *pipelineConn, *resultConn;
	PGresult   *res;

	pipelineConn = PQconnectdb(conninfo);

	if (PQstatus(pipelineConn) != CONNECTION_OK)
	{
		exit_nicely(pipelineConn);
	}

	resultConn = PQconnectdb(conninfo);

	if (PQstatus(resultConn) != CONNECTION_OK)
	{
		exit_nicely(resultConn);
	}

	ExecExtendedQuery(pipelineConn, "set gp_resource_group_bypass='on'", false);
	ExecExtendedQuery(pipelineConn, "set application_name='bypass_guc'", false);
	ExecExtendedQuery(pipelineConn, "select pg_sleep(3)", true);

	pg_usleep(1000000L);	/* wait 1s */

	CheckBypassStatus(resultConn, "bypass_guc", 1);
	CheckReportedResgroup(resultConn, "bypass_guc", "admin_group");
	PQexec(resultConn, "SELECT pg_terminate_backend(pid) from pg_stat_activity where application_name = 'bypass_guc'");
	PQfinish(resultConn);
	PQfinish(pipelineConn);

}

static void
TestCatalogQuery(const char* conninfo)
{
	PGconn     *pipelineConn, *resultConn;
	PGresult   *res;

	pipelineConn = PQconnectdb(conninfo);

	if (PQstatus(pipelineConn) != CONNECTION_OK)
	{
		exit_nicely(pipelineConn);
	}

	resultConn = PQconnectdb(conninfo);

	if (PQstatus(resultConn) != CONNECTION_OK)
	{
		exit_nicely(resultConn);
	}

	ExecExtendedQuery(pipelineConn, "select count(*) from pg_catalog.pg_authid", false);
	ExecExtendedQuery(pipelineConn, "set application_name='catalog_query'", false);
	ExecExtendedQuery(pipelineConn, "select pg_sleep(3)", true);

	pg_usleep(1000000L);	/* wait 1s */

	CheckBypassStatus(resultConn, "catalog_query", 0);
	CheckReportedResgroup(resultConn, "catalog_query", "admin_group");
	PQexec(resultConn, "SELECT pg_terminate_backend(pid) from pg_stat_activity where application_name = 'catalog_query'");
	PQfinish(resultConn);
	PQfinish(pipelineConn);

}

static void
TestBypassGUCBegin(const char* conninfo)
{
	PGconn     *pipelineConn, *resultConn;
	PGresult   *res;

	pipelineConn = PQconnectdb(conninfo);

	if (PQstatus(pipelineConn) != CONNECTION_OK)
	{
		exit_nicely(pipelineConn);
	}

	resultConn = PQconnectdb(conninfo);

	if (PQstatus(resultConn) != CONNECTION_OK)
	{
		exit_nicely(resultConn);
	}

	ExecExtendedQuery(pipelineConn, "set gp_resource_group_bypass='on'", false);
	ExecExtendedQuery(pipelineConn, "BEGIN", false);
	ExecExtendedQuery(pipelineConn, "set application_name='bypass_guc_begin'", false);
	ExecExtendedQuery(pipelineConn, "select pg_sleep(3)", true);

	pg_usleep(1000000L);	/* wait 1s */

	CheckBypassStatus(resultConn, "bypass_guc_begin", 1);
	CheckReportedResgroup(resultConn, "bypass_guc_begin", "admin_group");
	PQexec(resultConn, "SELECT pg_terminate_backend(pid) from pg_stat_activity where application_name = 'bypass_guc_begin'");
	PQfinish(resultConn);
	PQfinish(pipelineConn);

}

static void
TestMemoryIntensive(const char* conninfo)
{
	PGconn     *pipelineConn, *resultConn;
	PGresult   *res;
	const char *query = "select t1.f, t2.f "
						"from (select md5(i::text || '-1') as f from generate_series(1, 10000000) i) t1 "
						"inner join (select md5(i::text || '-2') as f from generate_series(1, 10000000) i) t2 "
						"on t2.f = t1.f ";

	pipelineConn = PQconnectdb(conninfo);

	if (PQstatus(pipelineConn) != CONNECTION_OK)
	{
		exit_nicely(pipelineConn);
	}

	resultConn = PQconnectdb(conninfo);

	if (PQstatus(resultConn) != CONNECTION_OK)
	{
		exit_nicely(resultConn);
	}

	ExecExtendedQuery(pipelineConn, "set application_name='memory_intensive'", false);
	ExecExtendedQuery(pipelineConn, query, true);

	pg_usleep(1000000L);	/* wait 1s */

	CheckBypassStatus(resultConn, "memory_intensive", 0);
	CheckReportedResgroup(resultConn, "memory_intensive", "admin_group");

	res = PQexecFinish(pipelineConn);

	if (PQresultStatus(res) != PGRES_TUPLES_OK)
	{
		printf("memory_intensive query failed:\n%s\n", PQerrorMessage(pipelineConn));
		failed = true;
	}

	PQfinish(resultConn);
	PQfinish(pipelineConn);
}

static void
exit_nicely(PGconn *conn)
{
PQfinish(conn);
exit(1);
}

int
main(int argc, char **argv)
{
const char *conninfo = "dbname = isolation2resgrouptest";
char	   *msg;
PGconn     *setupConn, pipelineConn, *resultConn;
PGresult   *res;

setupConn = PQconnectdb(conninfo);
if (PQstatus(setupConn) == CONNECTION_BAD)
{
	msg = pstrdup(PQerrorMessage(setupConn));
	PQfinish(setupConn);
	printf("%s", msg);
	exit(1);
}

printf("Running resgroup_query_pipelining_test\n");

TestSetup(setupConn);

TestSetRole(conninfo);
TestSuperuserSet(conninfo);
TestBypassGUC(conninfo);
TestBypassGUCBegin(conninfo);
TestCatalogQuery(conninfo);
TestMemoryIntensive(conninfo);

TestTeardown(setupConn);

printf("Finished resgroup_query_pipelining_test\n");

if (failed)
	return 1;
return 0;
} 
