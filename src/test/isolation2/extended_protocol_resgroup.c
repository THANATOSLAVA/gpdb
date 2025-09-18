/*
 * extended_protocol_resgroup.c
 *
 * This program is to test whether exetend-queries can be controled properly 
 * by resource resgroup.
 *
 */

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/types.h>
#include "libpq-fe.h"

/* for ntohl/htonl */
#include <netinet/in.h>
#include <arpa/inet.h>

static void
exit_nicely(PGconn *conn)
{
	PQfinish(conn);
	exit(1);
}

int
main(int argc, char **argv)
{
	const char *conninfo;
	PGconn     *conn;
	PGresult   *res;
	const char *paramValues[1];

	/*
	 * If the user supplies a parameter on the command line, use it as the
	 * conninfo string; otherwise default to setting dbname=postgres and using
	 * environment variables or defaults for all other connection parameters.
	 */
	if (argc > 1)
		conninfo = argv[1];
	else
		conninfo = "dbname = postgres";

	/* Make a connection to the database */
	conn = PQconnectdb(conninfo);

	/* Check to see that the backend connection was successfully made */
	if (PQstatus(conn) != CONNECTION_OK)
	{
		fprintf(stderr, "Connection to database failed: %s",
				PQerrorMessage(conn));
		exit_nicely(conn);
	}

	PQexec(conn, "CREATE RESOURCE GROUP rg_memory_test WITH(cpu_rate_limit=10, memory_limit=30);");
	PQexec(conn, "CREATE ROLE role_memory_test RESOURCE GROUP rg_memory_test;");
	PQexec(conn, "SET ROLE TO role_memory_test;");

	PQexec(conn, "create table t_extended_protocol_resgroup(c int) distributed randomly;");
	PQexec(conn, "insert into t_extended_protocol_resgroup select * from generate_series(1, 10);");

	PQexec(conn, "set gp_log_resgroup_memory = 1;");
	PQprepare(conn, "extend_query_resgroup",
			  "select * from t_extended_protocol_resgroup where c > $1 for update",
			  1, NULL);

	paramValues[0] = "0";
	res = PQexecPrepared(conn, "extend_query_resgroup", 1,
						 paramValues, NULL, NULL, 0);

	if (PQresultStatus(res) != PGRES_TUPLES_OK)
		printf("%s", PQresultErrorMessage(res));
	else if (PQntuples(res) != 10)
		printf("expected 10 tuples but getting %d tuples.", PQntuples(res));
	else
		printf("%s", "extended_protocol_resgroup test ok!\n");

	PQclear(res);

	/* Clean up old objects safely */
	PQexec(conn, "reset role;");
	PQexec(conn, "DROP TABLE IF EXISTS t_extended_protocol_resgroup;");
	PQexec(conn, "DROP ROLE IF EXISTS role_memory_test;");
	PQexec(conn, "DROP RESOURCE GROUP rg_memory_test;");

	PQfinish(conn);

	return 0;
}

