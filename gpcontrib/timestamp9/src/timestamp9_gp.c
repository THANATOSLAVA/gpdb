/*
 * This file contains Greenplum specific utilities that the upstream maintainer
 * doesn't like. E.g., the timestamp9tz data type.
 * See: https://github.com/fvannee/timestamp9/issues/9
 *
 * For Greenplum specific utilities should go here to ease our pain of merging
 * upstream codes.
 */

#include "postgres.h"

#include "access/hash.h"
#include "catalog/pg_type.h"
#include "libpq/pqformat.h"
#include "utils/array.h"
#include "utils/builtins.h"
#include "utils/timestamp.h"
#include "utils/date.h"
#include "utils/datetime.h"
#include "parser/scansup.h"
#include "pgtime.h"

#include <time.h>

#include "timestamp9.h"

#define kT_ns_in_s  (int64_t)1000000000
#define kT_ns_in_us (int64_t)1000

/* Once we upgrade to GPDB7 or add this macro to GPDB6, we can remove these definitions. */
#ifndef IS_VALID_TIMESTAMP
/* Timestamp limits */
#define MIN_TIMESTAMP   INT64CONST(-211813488000000000)
/* == (DATETIME_MIN_JULIAN - POSTGRES_EPOCH_JDATE) * USECS_PER_DAY */
#define END_TIMESTAMP   INT64CONST(9223371331200000000)
/* == (TIMESTAMP_END_JULIAN - POSTGRES_EPOCH_JDATE) * USECS_PER_DAY */
#define IS_VALID_TIMESTAMP(t) (MIN_TIMESTAMP <= (t) && (t) < END_TIMESTAMP)
#endif

typedef long long timestamp9_ntz;
typedef timestamp9 timestamp9_ltz;

#define DatumGetTimestamp9LTz(X)	DatumGetTimestamp9(X)
#define Timestamp9LTzGetDatum(X)	((Datum) (X))

#define PG_GETARG_TIMESTAMP9LTZ(n)	DatumGetTimestamp9LTz(PG_GETARG_DATUM(n))
#define PG_RETURN_TIMESTAMP9LTZ(x)	return Timestamp9LTzGetDatum(x)

#define DatumGetTimestamp9NTz(X)       	((timestamp9_ntz) (X))
#define Timestamp9NTzGetDatum(X)       	((Datum) (X))

#define PG_GETARG_TIMESTAMP9NTZ(n)	DatumGetTimestamp9NTz(PG_GETARG_DATUM(n))
#define PG_RETURN_TIMESTAMP9NTZ(x)	return Timestamp9NTzGetDatum(x)

/* I/O functions for timestamp9_ntz. */
PG_FUNCTION_INFO_V1(timestamp9_ntz_in);
PG_FUNCTION_INFO_V1(timestamp9_ntz_out);
PG_FUNCTION_INFO_V1(timestamp9_ntz_recv);
PG_FUNCTION_INFO_V1(timestamp9_ntz_send);

/* Type conversion for timestamp9_ntz. */
PG_FUNCTION_INFO_V1(timestamp9_ntz_to_timestamp9_ltz);
PG_FUNCTION_INFO_V1(timestamp9_ltz_to_timestamp9_ntz);
PG_FUNCTION_INFO_V1(timestamp9_ntz_to_timestamptz);
PG_FUNCTION_INFO_V1(timestamptz_to_timestamp9_ntz);
PG_FUNCTION_INFO_V1(timestamp9_ntz_to_timestamp);
PG_FUNCTION_INFO_V1(timestamp_to_timestamp9_ntz);
PG_FUNCTION_INFO_V1(timestamp9_ntz_to_date);
PG_FUNCTION_INFO_V1(date_to_timestamp9_ntz);
PG_FUNCTION_INFO_V1(bigint_to_timestamp9_ntz);

/* Operators for timestamp9_ntz */
PG_FUNCTION_INFO_V1(timestamp9_ntz_eq);
PG_FUNCTION_INFO_V1(timestamp9_ntz_ne);
PG_FUNCTION_INFO_V1(timestamp9_ntz_lt);
PG_FUNCTION_INFO_V1(timestamp9_ntz_le);
PG_FUNCTION_INFO_V1(timestamp9_ntz_gt);
PG_FUNCTION_INFO_V1(timestamp9_ntz_ge);
PG_FUNCTION_INFO_V1(bt_timestamp9_ntz_cmp);

/* MAX(), MIN() aggregates */
PG_FUNCTION_INFO_V1(timestamp9_ntz_larger);
PG_FUNCTION_INFO_V1(timestamp9_ntz_smaller);

/* Arithmatic operation */
PG_FUNCTION_INFO_V1(timestamp9_ntz_interval_pl);
PG_FUNCTION_INFO_V1(interval_timestamp9_ntz_pl);
PG_FUNCTION_INFO_V1(timestamp9_ntz_interval_mi);

/* Helper functions. */
static TimestampTz timestamp2timestamptz(Timestamp timestamp);
static Timestamp timestamptz2timestamp(TimestampTz timestamp);
static Timestamp timestamp9_ntz_to_timestamp_internal(timestamp9_ntz ts9ntz);
static timestamp9_ntz timestamp_to_timestamp9_ntz_internal(Timestamp ts);

static TimestampTz
timestamp2timestamptz(Timestamp timestamp)
{
	TimestampTz result;
	struct pg_tm tt;
	struct pg_tm* tm = &tt;
	fsec_t fsec;
	int tz;

	if (TIMESTAMP_NOT_FINITE(timestamp))
		result = timestamp;
	else
	{
		if (timestamp2tm(timestamp, NULL, tm, &fsec, NULL, NULL) != 0)
			ereport(ERROR,
					(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
						errmsg("timestamp out of range")));

		tz = DetermineTimeZoneOffset(tm, session_timezone);

		if (tm2timestamp(tm, fsec, &tz, &result) != 0)
			ereport(ERROR,
					(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
						errmsg("timestamp out of range")));
	}

	return result;
}

static Timestamp
timestamptz2timestamp(TimestampTz timestamp)
{
	Timestamp result;
	struct pg_tm tt;
	struct pg_tm* tm = &tt;
	fsec_t fsec;
	int tz;

	if (TIMESTAMP_NOT_FINITE(timestamp))
		result = timestamp;
	else
	{
		if (timestamp2tm(timestamp, &tz, tm, &fsec, NULL, NULL) != 0)
			ereport(ERROR,
				(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
				 errmsg("timestamp out of range")));
		if (tm2timestamp(tm, fsec, NULL, &result) != 0)
			ereport(ERROR,
				(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
				 errmsg("timestamp out of range")));
	}
	return result;
}

/*
 * We don't need to check overflow/validate value range when converting
 * timestamp9_ntz to timestamp, since the range of timestamp is wider than
 * timestamp9_ntz.
 */
static Timestamp
timestamp9_ntz_to_timestamp_internal(timestamp9_ntz ts9ntz)
{
	Timestamp ts = ts9ntz / 1000;
	ts -= ((POSTGRES_EPOCH_JDATE - UNIX_EPOCH_JDATE) * SECS_PER_DAY * USECS_PER_SEC);
	return ts;
}

static timestamp9_ntz
timestamp_to_timestamp9_ntz_internal(Timestamp ts)
{
	timestamp9_ntz ts9ntz;
	ts += ((POSTGRES_EPOCH_JDATE - UNIX_EPOCH_JDATE) * SECS_PER_DAY * USECS_PER_SEC);
	ts9ntz = ts * 1000;
	if (ts9ntz / 1000 != ts || !IS_VALID_TIMESTAMP9(ts9ntz))
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("overflow happens when converting Timestamp to timestamp9_ntz"),
			 errhint("the input timestamp should be within range ['1700-01-01 00:00:00.000000000', '2262-01-01 00:00:00.000000000')")));
	return ts9ntz;
}

/*
 *	timestamp9_ntz_in		- converts cstring to timestamp9_ntz
 *
 *	Most of the codes are directly copied from timestamp9_ntz_in in timestamp9.c, except
 *	that we don't apply timezone offset after parsing the timestamp since timestamp9_ntz
 *	is equivalent to timestamp (while timestamp9_ltz is equivalent to timestamptz).
 */
Datum
timestamp9_ntz_in(PG_FUNCTION_ARGS)
{
	char *str = PG_GETARG_CSTRING(0);

	timestamp9_ntz result = 0ll;
	fsec_t fsec;
	struct pg_tm tt;
	struct pg_tm* p_tm = &tt;
	int dtype;
	int tz;
	int nf;
	char *field[MAXDATEFIELDS];
	int ftype[MAXDATEFIELDS];
	char lowstr[MAXDATELEN + MAXDATEFIELDS];
	long long ratio;
	bool fractional_valid = false;
	size_t len = strlen(str);
	int parsed_length;
	long long ns;

	if (len > MAXDATELEN)
	{
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("input string too long. invalid input format for timestamp9_ntz")));
	}

	/* first try the raw nanosecond bigint format: eg. 1554809728000100000 */
	if(sscanf(str, "%lld%n", &ns, &parsed_length) == 1)
	{
		if ((size_t)parsed_length == len)
		{
			/*
			 * Convert 'long long int' back to cstring to check if the value
			 * if out of range.
			 */
			if (strncmp(str, psprintf("%lld", ns), MAXDATELEN) == 0)
			{
				if (!IS_VALID_TIMESTAMP9(ns))
					ereport(ERROR,
						(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
						 errmsg("timestamp9_ntz is out of range"),
						 errhint("the input nanoseconds should be within range [%ld, %ld) which is corresponding to ['1700-01-01 00:00:00.000000000', '2262-01-01 00:00:00.000000000')",
							 MIN_TIMESTAMP9, END_TIMESTAMP9)));
				PG_RETURN_TIMESTAMP9NTZ(ns);
			}
			ereport(ERROR,
				(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
				 errmsg("value \"%s\" is out of range for type timestamp_ntz", str)));
		}
	}

	ratio = parse_fractional_ratio(str, len, &fractional_valid);

	/* then try postgres parsing of up-to microsecond fractional second timestamp (to allow greater flexibility in input) */
	if (ratio <= 100 ||
		ParseDateTime(str, lowstr, MAXDATELEN + MAXDATEFIELDS, field, ftype, MAXDATEFIELDS, &nf) != 0 ||
		DecodeDateTime(field, ftype, nf, &dtype, p_tm, &fsec, &tz) != 0)
	{
		/* it doesn't work - try our own simple parsing then */
		struct tm tm_ = {0};
		long long ns;
		char gmt_offset_str[TZ_STRLEN_MAX + 1] = "";
		int num_read;
		time_t tt;

		num_read = sscanf(str, "%d-%d-%d %d:%d:%d.%lld %255s", &tm_.tm_year, &tm_.tm_mon, &tm_.tm_mday, &tm_.tm_hour, &tm_.tm_min, &tm_.tm_sec, &ns, gmt_offset_str);
		if ((num_read == 7 || num_read == 8) && fractional_valid)
		{
			int gmt_offset_str_len = strlen(gmt_offset_str);
			struct pg_tm temp_tm = {0};
			temp_tm.tm_year = tm_.tm_year;
			temp_tm.tm_mon = tm_.tm_mon;
			temp_tm.tm_mday = tm_.tm_mday;
			if (gmt_offset_str_len != 0)
			{
				/* If we have specified the timezone, try to decode it. */
				parse_sane_timezone(&temp_tm, gmt_offset_str);
			}

			tm_.tm_year -= 1900;
			tm_.tm_mon--;
			tt = timegm(&tm_);

			result = (long long)tt * kT_ns_in_s;
			/* Check overflow and validate the range. */
			if (result / kT_ns_in_s != tt || !IS_VALID_TIMESTAMP9(result))
				ereport(ERROR, (errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
						errmsg("timestamp9_ntz is out of range"),
						errhint("the input timestamp should be within the range ['1700-01-01 00:00:00.000000000', '2262-01-01 00:00:00.000000000')")));

			/* We don't need to validate the nanoseconds part if the date time has already been within the range. */
			result += (ns * ratio);
		}
		else
		{
			ereport(ERROR,
				(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
				 errmsg("invalid input format for timestamp9_ntz, required format y-m-d h:m:s.ns \"%s\"",
					str)));
		}
		PG_RETURN_TIMESTAMP9NTZ(result);
	}

	switch (dtype)
	{
	case DTK_DATE:
	{
		Timestamp pg_ts;
		if (tm2timestamp(p_tm, fsec, NULL /*tz*/, &pg_ts) != 0)
		{
			ereport(ERROR,
				(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
				 errmsg("invalid input format for timestamp9_ntz, required format y-m-d h:m:s.ns \"%s\"",
					str)));
		}
		result = timestamp_to_timestamp9_ntz_internal(pg_ts);
		break;
	}
	default:
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("invalid input format for timestamp9_ntz, required format y-m-d h:m:s.ns \"%s\"",
				str)));
	}

	PG_RETURN_TIMESTAMP9NTZ(result);
}

/*
 *	timestamp9_ntz_out		- converts timestamp9_ntz to cstring.
 */
Datum
timestamp9_ntz_out(PG_FUNCTION_ARGS)
{
	timestamp9_ntz arg1 = PG_GETARG_TIMESTAMP9NTZ(0);
	char *result = (char *) palloc0(41);
	time_t secs = (time_t)(arg1 / kT_ns_in_s);
	struct pg_tm *tm_;
	size_t offset;
	long long int mod = (arg1 % kT_ns_in_s);
	if (mod < 0)
	{
		mod += kT_ns_in_s;
		secs -= 1;
	}

	tm_ = pg_gmtime(&secs);
	if (!tm_)
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("timestamp9_ntz out of range")));

	offset = pg_strftime(result, 41, "%Y-%m-%d %H:%M:%S", tm_);
	sprintf(result + offset, ".%09lld", mod);

	PG_RETURN_CSTRING(result);
}

/*
 *	timestamp9_ntz_recv		- converts external binary format to timestamp9_ntz
 */
Datum
timestamp9_ntz_recv(PG_FUNCTION_ARGS)
{
	StringInfo buf = (StringInfo) PG_GETARG_POINTER(0);
	timestamp9_ntz ts9ntz = (timestamp9_ntz) pq_getmsgint64(buf);

	if (!IS_VALID_TIMESTAMP9(ts9ntz))
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("timestamp9_ntz out of range"),
			 errhint("the input timestamp should be within the range ['1700-01-01 00:00:00.000000000', '2262-01-01 00:00:00.000000000')")));

	PG_RETURN_TIMESTAMP9NTZ(ts9ntz);
}

/*
 *	timestamp9_ntz_send		- converts timestamp9_ntz to binary format
 */
Datum
timestamp9_ntz_send(PG_FUNCTION_ARGS)
{
	timestamp9_ntz arg1 = PG_GETARG_TIMESTAMP9NTZ(0);
	StringInfoData buf;

	pq_begintypsend(&buf);
	pq_sendint64(&buf, arg1);
	PG_RETURN_BYTEA_P(pq_endtypsend(&buf));
}

Datum
timestamp9_ntz_to_timestamp9_ltz(PG_FUNCTION_ARGS)
{
	timestamp9_ntz ts9ntz = PG_GETARG_TIMESTAMP9NTZ(0);
	timestamp9_ltz ts9ltz;
	struct pg_tm tt, *tm = &tt;
	fsec_t fsec = 0;
	int tz;
	Timestamp timestamp = timestamp9_ntz_to_timestamp_internal(ts9ntz);

	if (timestamp2tm(timestamp, NULL, tm, &fsec, NULL, NULL) != 0)
	{
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("timestamp9_ntz out of range: \"%lld\"",
				ts9ntz)));
	}

	tz = DetermineTimeZoneOffset(tm, session_timezone);

	ts9ltz = ts9ntz + tz * kT_ns_in_s;

	if (!IS_VALID_TIMESTAMP9(ts9ltz))
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("timestamp9_ltz out of range"),
			 errhint("the input timestamp should be within the range ['1700-01-01 00:00:00.000000000 +0000', '2262-01-01 00:00:00.000000000 +0000')")));

	PG_RETURN_TIMESTAMP9LTZ(ts9ltz);
}

Datum
timestamp9_ltz_to_timestamp9_ntz(PG_FUNCTION_ARGS)
{
	timestamp9_ltz ts9ltz = PG_GETARG_TIMESTAMP9LTZ(0);
	timestamp9_ntz ts9ntz;
	Timestamp ts;
	struct pg_tm tt, *tm = &tt;
	fsec_t fsec = 0;
	int tz;
	int64_t tzns;

	ts = DatumGetTimestamp(DirectFunctionCall1(timestamp9_to_timestamp, Timestamp9LTzGetDatum(ts9ltz)));
	if (timestamp2tm(ts, NULL, tm, &fsec, NULL, NULL) != 0)
	{
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("timestamp9_ltz out of range")));
	}

	tz = DetermineTimeZoneOffset(tm, session_timezone);
	tzns = tz * kT_ns_in_s;

	/* Check overflow and validate the timestamp range. */
	ts9ntz = ts9ltz - tzns;
	if (ts9ntz + tzns != ts9ltz || !IS_VALID_TIMESTAMP9(ts9ntz))
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("timestamp9 out of range")));

	PG_RETURN_TIMESTAMP9NTZ(ts9ntz);
}

Datum
timestamp9_ntz_to_timestamptz(PG_FUNCTION_ARGS)
{
	timestamp9_ntz ts9ntz = PG_GETARG_TIMESTAMP9NTZ(0);
	Timestamp ts = timestamp9_ntz_to_timestamp_internal(ts9ntz);
	PG_RETURN_TIMESTAMPTZ(timestamp2timestamptz(ts));
}

Datum
timestamptz_to_timestamp9_ntz(PG_FUNCTION_ARGS)
{
	TimestampTz tstz = PG_GETARG_TIMESTAMPTZ(0);
	Timestamp ts = timestamptz2timestamp(tstz);
	PG_RETURN_TIMESTAMP9NTZ(timestamp_to_timestamp9_ntz_internal(ts));
}

Datum
timestamp9_ntz_to_timestamp(PG_FUNCTION_ARGS)
{
	timestamp9_ntz ts9ntz = PG_GETARG_TIMESTAMP9NTZ(0);
	bool is_implicit_cast = !(PG_GETARG_BOOL(2));
	Timestamp ts;

	if (is_implicit_cast && !enable_implicit_cast_ts9ntz_to_ts)
	{
		ereport(ERROR,
			(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
			 errmsg("implicitly cast timestamp9_ntz to timestamp is not allowed"),
			 errhint("either set 'timestamp9.enable_implicit_cast_timestamp9_ntz_to_timestamp' to 'on' or "
				 "do it explicitly")));
	}

	ts = timestamp9_ntz_to_timestamp_internal(ts9ntz);
	PG_RETURN_TIMESTAMP(ts);
}

Datum
timestamp_to_timestamp9_ntz(PG_FUNCTION_ARGS)
{
	Timestamp ts = PG_GETARG_TIMESTAMP(0);
	PG_RETURN_TIMESTAMP9NTZ(timestamp_to_timestamp9_ntz_internal(ts));
}

Datum
timestamp9_ntz_to_date(PG_FUNCTION_ARGS)
{
	timestamp9_ntz ts9ntz = PG_GETARG_TIMESTAMP9NTZ(0);
	Timestamp ts;
	DateADT result;
	struct pg_tm tt,
		*tm = &tt;
	fsec_t fsec;

        ts = timestamp9_ntz_to_timestamp_internal(ts9ntz);
	if (timestamp2tm(ts, NULL, tm, &fsec, NULL, NULL) != 0)
		ereport(ERROR,
				(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
					errmsg("timestamp out of range")));

	result = date2j(tm->tm_year, tm->tm_mon, tm->tm_mday) - POSTGRES_EPOCH_JDATE;

	PG_RETURN_DATEADT(result);
}

Datum
date_to_timestamp9_ntz(PG_FUNCTION_ARGS)
{
	DateADT date = PG_GETARG_DATEADT(0);
	Timestamp ts = date2timestamp_no_overflow(date);
	PG_RETURN_TIMESTAMP9NTZ(timestamp_to_timestamp9_ntz_internal(ts));
}

Datum
bigint_to_timestamp9_ntz(PG_FUNCTION_ARGS)
{
	long long bigint = PG_GETARG_INT64(0);
	if (!IS_VALID_TIMESTAMP9(bigint))
		ereport(ERROR, (errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
				errmsg("timestamp9_ntz out of range"),
				errhint("the input bigint should be within range [%ld, %ld) which is corresponding to ['1700-01-01 00:00:00.000000000', '2262-01-01 00:00:00.000000000')",
					MIN_TIMESTAMP9, END_TIMESTAMP9)));
	PG_RETURN_TIMESTAMP9NTZ(bigint);
}

Datum
timestamp9_ntz_eq(PG_FUNCTION_ARGS)
{
	PG_RETURN_BOOL(PG_GETARG_TIMESTAMP9NTZ(0) == PG_GETARG_TIMESTAMP9NTZ(1));
}

Datum
timestamp9_ntz_ne(PG_FUNCTION_ARGS)
{
	PG_RETURN_BOOL(PG_GETARG_TIMESTAMP9NTZ(0) != PG_GETARG_TIMESTAMP9NTZ(1));
}

Datum
timestamp9_ntz_lt(PG_FUNCTION_ARGS)
{
	PG_RETURN_BOOL(PG_GETARG_TIMESTAMP9NTZ(0) < PG_GETARG_TIMESTAMP9NTZ(1));
}

Datum
timestamp9_ntz_le(PG_FUNCTION_ARGS)
{
	PG_RETURN_BOOL(PG_GETARG_TIMESTAMP9NTZ(0) <= PG_GETARG_TIMESTAMP9NTZ(1));
}

Datum
timestamp9_ntz_gt(PG_FUNCTION_ARGS)
{
	PG_RETURN_BOOL(PG_GETARG_TIMESTAMP9NTZ(0) > PG_GETARG_TIMESTAMP9NTZ(1));
}

Datum
timestamp9_ntz_ge(PG_FUNCTION_ARGS)
{
	PG_RETURN_BOOL(PG_GETARG_TIMESTAMP9NTZ(0) >= PG_GETARG_TIMESTAMP9NTZ(1));
}

Datum
bt_timestamp9_ntz_cmp(PG_FUNCTION_ARGS)
{
	timestamp9_ntz a = PG_GETARG_TIMESTAMP9NTZ(0);
	timestamp9_ntz b = PG_GETARG_TIMESTAMP9NTZ(1);

	PG_RETURN_INT32((a < b) ? -1 : (a > b));
}

Datum timestamp9_ntz_larger(PG_FUNCTION_ARGS)
{
	timestamp9_ntz a = PG_GETARG_TIMESTAMP9NTZ(0);
	timestamp9_ntz b = PG_GETARG_TIMESTAMP9NTZ(1);
	if (a > b)
		PG_RETURN_TIMESTAMP9NTZ(a);
	else
		PG_RETURN_TIMESTAMP9NTZ(b);
}

Datum timestamp9_ntz_smaller(PG_FUNCTION_ARGS)
{
	timestamp9_ntz a = PG_GETARG_TIMESTAMP9NTZ(0);
	timestamp9_ntz b = PG_GETARG_TIMESTAMP9NTZ(1);
	if (a < b)
		PG_RETURN_TIMESTAMP9NTZ(a);
	else
		PG_RETURN_TIMESTAMP9NTZ(b);
}

Datum timestamp9_ntz_interval_pl(PG_FUNCTION_ARGS)
{
	timestamp9_ntz ts9ntz = PG_GETARG_TIMESTAMP9NTZ(0);
	Interval* intvl = PG_GETARG_INTERVAL_P(1);
	timestamp9_ntz new_ts9ntz;
	Timestamp ts;
	Datum ts_datum;

	ts_datum = TimestampGetDatum(timestamp9_ntz_to_timestamp_internal(ts9ntz));

	ts = DatumGetTimestamp(DirectFunctionCall2(timestamp_pl_interval, ts_datum, IntervalPGetDatum(intvl)));
	new_ts9ntz = timestamp_to_timestamp9_ntz_internal(ts);
        new_ts9ntz += ts9ntz % 1000;
	if (!IS_VALID_TIMESTAMP9(new_ts9ntz))
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("timestamp9 out of range"),
			 errhint("the result of arithmetic operation is out of range ['1700-01-01 00:00:00.000000000', '2262-01-01 00:00:00.000000000')")));
	PG_RETURN_TIMESTAMP9NTZ(new_ts9ntz);
}

Datum
interval_timestamp9_ntz_pl(PG_FUNCTION_ARGS)
{
	Interval* intvl = PG_GETARG_INTERVAL_P(0);
	timestamp9_ntz ts9ntz = PG_GETARG_TIMESTAMP9NTZ(1);
	timestamp9_ntz new_ts9ntz;
	Timestamp ts;
	Datum ts_datum;

	ts_datum = TimestampGetDatum(timestamp9_ntz_to_timestamp_internal(ts9ntz));

	ts = DatumGetTimestamp(DirectFunctionCall2(timestamp_pl_interval, ts_datum, IntervalPGetDatum(intvl)));
	new_ts9ntz = timestamp_to_timestamp9_ntz_internal(ts);
	new_ts9ntz += ts9ntz % 1000;
	if (!IS_VALID_TIMESTAMP9(new_ts9ntz))
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("timestamp9 out of range"),
			 errhint("the result of arithmetic operation is out of range ['1700-01-01 00:00:00.000000000', '2262-01-01 00:00:00.000000000')")));
	PG_RETURN_TIMESTAMP9NTZ(new_ts9ntz);
}

Datum timestamp9_ntz_interval_mi(PG_FUNCTION_ARGS)
{
	timestamp9_ntz ts9ntz = PG_GETARG_TIMESTAMP9NTZ(0);
	Interval *intvl = PG_GETARG_INTERVAL_P(1);
	Interval tspan;
	timestamp9_ntz new_ts9ntz;
	Timestamp ts;
	Datum ts_datum;

	tspan.month = -intvl->month;
	tspan.day = -intvl->day;
	tspan.time = -intvl->time;

	ts_datum = TimestampGetDatum(timestamp9_ntz_to_timestamp_internal(ts9ntz));

	ts = DatumGetTimestamp(DirectFunctionCall2(timestamp_pl_interval, ts_datum, IntervalPGetDatum(&tspan)));
	new_ts9ntz = timestamp_to_timestamp9_ntz_internal(ts);
	new_ts9ntz += ts9ntz % 1000;
	if (!IS_VALID_TIMESTAMP9(new_ts9ntz))
		ereport(ERROR,
			(errcode(ERRCODE_DATETIME_VALUE_OUT_OF_RANGE),
			 errmsg("timestamp9 out of range"),
			 errhint("the result of arithmetic operation is out of range ['1700-01-01 00:00:00.000000000', '2262-01-01 00:00:00.000000000')")));
	PG_RETURN_TIMESTAMP9NTZ(new_ts9ntz);
}
