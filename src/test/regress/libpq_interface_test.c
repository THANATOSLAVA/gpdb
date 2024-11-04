/*
 * libpq_interface_test.c
 *
 * This program is to test libpq interface.
 *
 */

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/types.h>
#include "libpq-fe.h"


static PGresult *
run_query(PGconn *conn, const char *query)
{
	PGresult *res = PQexec(conn, query);
	if (PQresultStatus(res) != PGRES_TUPLES_OK)
	{
		printf("%s:%d: Execution failed: %s", __FILE__, __LINE__,
			   PQresultErrorMessage(res));
		PQfinish(conn);
		exit(1);
	}
	printf("PQexec(conn, \"%s\")\n", query);
	return res;
}

/*
 * Converts oid to tablename
 *
 * Oids of user objects are not consistent across runs. This test relies on
 * consistent output (e.g. tablename). So, the solution for that is to convert
 * oids to tablenames.
 */
static char *
oid_to_tablename(PGconn *conn, Oid oid)
{
	char		buf[80];

	snprintf(buf, 80, "SELECT %d::regclass;", oid);

	PGresult *res = PQexec(conn, buf);
	if (PQresultStatus(res) != PGRES_TUPLES_OK)
	{
		printf("%s:%d: Execution failed: %s", __FILE__, __LINE__,
			   PQresultErrorMessage(res));
		PQfinish(conn);
		exit(1);
	}
	return PQgetvalue(res, 0, 0);
}

static void
print_result_attributes(PGconn *conn, PGresult *res)
{
	for (int i=0; i<PQnfields(res); i++)
	{
		printf("Attribute resno=%d name=%s tableoid='%s'::regclass::oid "
				"columnid=%d typeoid=%d size=%d\n",
			   i,
			   PQfname(res, i),
			   oid_to_tablename(conn, PQftable(res, i)),
			   PQftablecol(res, i),
			   PQftype(res, i),
			   PQfsize(res, i));
	}
	printf("\n");
}

int
main(int argc, char **argv)
{
	const char *conninfo;
	PGconn     *conn;
	PGresult   *res;
	char		buf[80];

	conninfo = argv[1];

	/* Make a connection to the database */
	conn = PQconnectdb(conninfo);
	if (PQstatus(conn) != CONNECTION_OK)
	{
		fprintf(stderr, "Connection to database failed: %s",
				PQerrorMessage(conn));
		PQfinish(conn);
		exit(1);
	}

	/*
	 * Test that calling PQftable() on a view without an underlying physical
	 * table still returns a valid oid (i.e. the view's oid).
	 *
	 * pg_settings is a view over a table valued function (TVF)
	 * pg_show_all_settings().
	 */
	res = run_query(conn, "SELECT source FROM pg_settings LIMIT 1;");
	print_result_attributes(conn, res);

	res = run_query(conn, "SELECT 42 FROM pg_settings LIMIT 1;");
	print_result_attributes(conn, res);

	res = run_query(conn, "SELECT col1 from my_const_view;");
	print_result_attributes(conn, res);

	res = run_query(conn, "SELECT col1 from my_tvf_view;");
	print_result_attributes(conn, res);

	res = run_query(conn, "SELECT col1 from my_tvf_view GROUP BY col1;");
	print_result_attributes(conn, res);

	res = run_query(conn, "SELECT v2.col1, v1.col1 from my_tvf_view AS v1, "
					"my_const_view AS v2;");
	print_result_attributes(conn, res);

	res = run_query(conn, "SELECT v2.col1, v1.col1, v2.col2, v1.col2 "
					"from my_tvf_view AS v1, my_const_view AS v2;");
	print_result_attributes(conn, res);

	PQclear(res);
	PQfinish(conn);

	return 0;
}
