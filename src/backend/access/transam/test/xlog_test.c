#include <stdarg.h>
#include <stddef.h>
#include <setjmp.h>
#include "cmockery.h"

#include "../xlog.c"

/* Memory context to hold exception (error) data */
static MemoryContext exception_cxt;

static void
KeepLogSeg_wrapper(XLogRecPtr recptr, XLogSegNo *logSegNo)
{
	KeepLogSeg(recptr, logSegNo);
}

static void
test_KeepLogSeg(void **state)
{
	XLogRecPtr recptr;
	XLogSegNo  _logSegNo;
	XLogCtlData xlogctl;

	xlogctl.replicationSlotMinLSN = InvalidXLogRecPtr;
	SpinLockInit(&xlogctl.info_lck);
	XLogCtl = &xlogctl;

	/*
	 * 64 segments per Xlog logical file.
	 * Configuring (3, 2), 3 log files and 2 segments to keep (3*64 + 2).
	 */
	wal_keep_segments = 194;

	/************************************************
	 * Current Delete greater than what keep wants,
	 * so, delete offset should get updated
	 ***********************************************/
	/* Current Delete pointer */
	_logSegNo = 3 * XLogSegmentsPerXLogId + 10;

	/*
	 * Current xlog location (4, 1)
	 * xrecoff = seg * 67108864 (64 MB segsize)
	 */
	recptr = ((uint64) 4) << 32 | (XLogSegSize * 1);

	KeepLogSeg_wrapper(recptr, &_logSegNo);
	assert_int_equal(_logSegNo, 63);
	/************************************************/


	/************************************************
	 * Current Delete smaller than what keep wants,
	 * so, delete offset should NOT get updated
	 ***********************************************/
	/* Current Delete pointer */
	_logSegNo = 60;

	/*
	 * Current xlog location (4, 1)
	 * xrecoff = seg * 67108864 (64 MB segsize)
	 */
	recptr = ((uint64) 4) << 32 | (XLogSegSize * 1);

	KeepLogSeg_wrapper(recptr, &_logSegNo);
	assert_int_equal(_logSegNo, 60);
	/************************************************/


	/************************************************
	 * Current Delete smaller than what keep wants,
	 * so, delete offset should NOT get updated
	 ***********************************************/
	/* Current Delete pointer */
	_logSegNo = 1 * XLogSegmentsPerXLogId + 60;

	/*
	 * Current xlog location (5, 8)
	 * xrecoff = seg * 67108864 (64 MB segsize)
	 */
	recptr = ((uint64) 5) << 32 | (XLogSegSize * 8);

	KeepLogSeg_wrapper(recptr, &_logSegNo);
	assert_int_equal(_logSegNo, 1 * XLogSegmentsPerXLogId + 60);
	/************************************************/

	/************************************************
	 * UnderFlow case, curent is lower than keep
	 ***********************************************/
	/* Current Delete pointer */
	_logSegNo = 2 * XLogSegmentsPerXLogId + 1;

	/*
	 * Current xlog location (3, 1)
	 * xrecoff = seg * 67108864 (64 MB segsize)
	 */
	recptr = ((uint64) 3) << 32 | (XLogSegSize * 1);

	KeepLogSeg_wrapper(recptr, &_logSegNo);
	assert_int_equal(_logSegNo, 1);
	/************************************************/

	/************************************************
	 * One more simple scenario of updating delete offset
	 ***********************************************/
	/* Current Delete pointer */
	_logSegNo = 2 * XLogSegmentsPerXLogId + 8;

	/*
	 * Current xlog location (5, 8)
	 * xrecoff = seg * 67108864 (64 MB segsize)
	 */
	recptr = ((uint64) 5) << 32 | (XLogSegSize * 8);

	KeepLogSeg_wrapper(recptr, &_logSegNo);
	assert_int_equal(_logSegNo, 2*XLogSegmentsPerXLogId + 6);
	/************************************************/

	/************************************************
	 * Do nothing if wal_keep_segments is not positive
	 ***********************************************/
	/* Current Delete pointer */
	wal_keep_segments = 0;
	_logSegNo = recptr / XLogSegSize - 3;

	KeepLogSeg_wrapper(recptr, &_logSegNo);
	assert_int_equal(_logSegNo, recptr / XLogSegSize - 3);

	wal_keep_segments = -1;

	KeepLogSeg_wrapper(recptr, &_logSegNo);
	assert_int_equal(_logSegNo, recptr / XLogSegSize - 3);
	/************************************************/
}

static void
test_KeepLogSeg_max_slot_wal_keep_size(void **state)
{
	XLogRecPtr recptr;
	XLogSegNo  _logSegNo;
	XLogCtlData xlogctl;

	xlogctl.replicationSlotMinLSN = ((uint64) 4) << 32 | (XLogSegSize * 0);
	SpinLockInit(&xlogctl.info_lck);
	XLogCtl = &xlogctl;

	/*
	 * 64 segments per Xlog logical file.
	 * Configuring (3, 2), 3 log files and 2 segments to keep (3*64 + 2).
	 */

	wal_keep_segments = 0;

	/************************************************
	 * Current Delete greater than what keep wants,
	 * so, delete offset should get updated.
	 * max_slot_wal_keep_size smaller than the segs
	 * that keeps wants, cut to max_slot_wal_keep_size_mb
	 ***********************************************/
	/* Current Delete pointer */
	_logSegNo = 4 * XLogSegmentsPerXLogId + 20;

	max_slot_wal_keep_size_mb = 5 * 64;

	/*
	 * Current xlog location (4, 10)
	 * xrecoff = seg * 67108864 (64 MB segsize)
	 */
	recptr = ((uint64) 4) << 32 | (XLogSegSize * 10);

	KeepLogSeg_wrapper(recptr, &_logSegNo);
	/* 4 * 64 + 10 - 5 (max_slot_wal_keep_size) */
	assert_int_equal(_logSegNo, 261);
	/************************************************/


	/************************************************
	 * Current Delete greater than what keep wants,
	 * so, delete offset should get updated.
	 * max_slot_wal_keep_size smaller than the segs
	 * that keeps wants, ignore max_slot_wal_keep_size_mb
	 ***********************************************/
	/* Current Delete pointer */
	_logSegNo = 4 * XLogSegmentsPerXLogId + 20;

	max_slot_wal_keep_size_mb = 10 * 64;

	/*
	 * Current xlog location (4, 1)
	 * xrecoff = seg * 67108864 (64 MB segsize)
	 */
	recptr = ((uint64) 4) << 32 | (XLogSegSize * 10);

	KeepLogSeg_wrapper(recptr, &_logSegNo);
	/* cut to the keep (xlogctl.replicationSlotMinLSN) */
	assert_int_equal(_logSegNo, 256);
	/************************************************/

	wal_keep_segments = 15;

	/************************************************
	 * Current Delete greater than what keep wants,
	 * so, delete offset should get updated.
	 * max_slot_wal_keep_size smaller than wal_keep_segments,
	 * max_slot_wal_keep_size doesn't take effect.
	 ***********************************************/
	/* Current Delete pointer */
	_logSegNo = 4 * XLogSegmentsPerXLogId + 20;
	max_slot_wal_keep_size_mb = 5 * 64;

	/*
	 * Current xlog location (4, 1)
	 * xrecoff = seg * 67108864 (64 MB segsize)
	 */
	recptr = ((uint64) 4) << 32 | (XLogSegSize * 10);

	KeepLogSeg_wrapper(recptr, &_logSegNo);
	/* 4 * 64 + 10 - 15 (wal_keep_segments) */
	assert_int_equal(_logSegNo, 251);
	/************************************************/
}

static void
test_buildInuseRpnameHash_different_length_rpnames(void **state)
{
	const char *rpnames = "4;test5;apple3;foo1;b";
	HASH_SEQ_STATUS hash_seq;
	int entryCount = 0;
	bool found = false;

	HTAB *htab = buildInuseRpnameHash(rpnames);
	assert_true(htab != NULL);

	/* Verify number of entries in hash table */
	hash_seq_init(&hash_seq, htab);
	while (hash_seq_search(&hash_seq) != NULL)
		entryCount++;
	assert_int_equal(entryCount, 4);

	/* Verify each expected restore point is present in the hash table */
	hash_search(htab, "test", HASH_FIND, &found);
	assert_true(found);
	hash_search(htab, "apple", HASH_FIND, &found);
	assert_true(found);
	hash_search(htab, "foo", HASH_FIND, &found);
	assert_true(found);
	hash_search(htab, "b", HASH_FIND, &found);
	assert_true(found);

	/* Negative test: this name is not inserted, so should not be found */
	hash_search(htab, "appl;e", HASH_FIND, &found);
	assert_false(found);
}

static void
test_buildInuseRpnameHash_rpnames_with_semicolons(void **state)
{
	const char *rpnames = "5;;test6;app;le4;foo;";
	HASH_SEQ_STATUS hash_seq;
	int entryCount = 0;
	bool found = false;

	HTAB *htab = buildInuseRpnameHash(rpnames);
	assert_true(htab != NULL);

	/* Verify number of entries in hash table */
	hash_seq_init(&hash_seq, htab);
	while (hash_seq_search(&hash_seq) != NULL)
		entryCount++;
	assert_int_equal(entryCount, 3);

	/* Verify each expected restore point is present in the hash table */
	hash_search(htab, ";test", HASH_FIND, &found);
	assert_true(found);
	hash_search(htab, "app;le", HASH_FIND, &found);
	assert_true(found);
	hash_search(htab, "foo;", HASH_FIND, &found);
	assert_true(found);

	/* Test input string with only semicolons */
	rpnames = ";;;;;;;;;;;;";
	PG_TRY();
	{
		buildInuseRpnameHash(rpnames);
		assert_false("No ereport(ERROR, ...) was called");
	}
	PG_CATCH();
	{
		ErrorData *edata;

		MemoryContextSwitchTo(exception_cxt);
		edata = CopyErrorData();

		/* Validate the expected error */
		assert_true(edata->sqlerrcode == ERRCODE_INVALID_TEXT_REPRESENTATION);
		assert_true(edata->elevel == ERROR);
		assert_string_equal(edata->message, "Unable to cleanup unused restorepoint snapshots - "
							"malformed restore point string: does not start with a digit");
	}
	PG_END_TRY();
}

static void
test_buildInuseRpnameHash_rpnames_with_whitespaces(void **state)
{
	/* Test valid input string with whitespaces */
	const char *rpnames = "4; foo7;foo bar4;bar ";

	HASH_SEQ_STATUS hash_seq;
	int entryCount = 0;
	bool found = false;

	HTAB *htab = buildInuseRpnameHash(rpnames);
	assert_true(htab != NULL);

	/* Verify number of entries in hash table */
	hash_seq_init(&hash_seq, htab);
	while (hash_seq_search(&hash_seq) != NULL)
		entryCount++;
	assert_int_equal(entryCount, 3);

	/* Verify each expected restore point is present in the hash table */
	hash_search(htab, " foo", HASH_FIND, &found);
	assert_true(found);
	hash_search(htab, "foo bar", HASH_FIND, &found);
	assert_true(found);
	hash_search(htab, "bar ", HASH_FIND, &found);
	assert_true(found);

	/* Test invalid input string with leading whitespace */
	rpnames = " 3;foo1;t";

	PG_TRY();
	{
		buildInuseRpnameHash(rpnames);
		assert_false("No ereport(ERROR, ...) was called");
	}
	PG_CATCH();
	{
		ErrorData *edata;

		MemoryContextSwitchTo(exception_cxt);
		edata = CopyErrorData();

		/* Validate the expected error */
		assert_true(edata->sqlerrcode == ERRCODE_INVALID_TEXT_REPRESENTATION);
		assert_true(edata->elevel == ERROR);
		assert_string_equal(edata->message, "Unable to cleanup unused restorepoint snapshots - "
								"malformed restore point string: does not start with a digit");
	}
	PG_END_TRY();

	/* Test invalid input string with whitespace in between */
	rpnames = "3;foo 1;t";
	PG_TRY();
	{
		buildInuseRpnameHash(rpnames);
		assert_false("No ereport(ERROR, ...) was called");
	}
	PG_CATCH();
	{
		ErrorData *edata;

		MemoryContextSwitchTo(exception_cxt);
		edata = CopyErrorData();

		/* Validate the expected error */
		assert_true(edata->sqlerrcode == ERRCODE_INVALID_TEXT_REPRESENTATION);
		assert_true(edata->elevel == ERROR);
		assert_string_equal(edata->message, "Unable to cleanup unused restorepoint snapshots - "
								"malformed restore point string: does not start with a digit");
	}
	PG_END_TRY();

	/* Test invalid input string with trailing whitespace */
	rpnames = "3;foo1;t ";

	PG_TRY();
	{
		buildInuseRpnameHash(rpnames);
		assert_false("No ereport(ERROR, ...) was called");
	}
	PG_CATCH();
	{
		ErrorData *edata;

		MemoryContextSwitchTo(exception_cxt);
		edata = CopyErrorData();

		/* Validate the expected error */
		assert_true(edata->sqlerrcode == ERRCODE_INVALID_TEXT_REPRESENTATION);
		assert_true(edata->elevel == ERROR);
		assert_string_equal(edata->message, "Unable to cleanup unused restorepoint snapshots - "
								"malformed restore point string: does not start with a digit");
	}
	PG_END_TRY();
}

static void
test_buildInuseRpnameHash_rpnames_with_numbers(void **state)
{
	const char *rpnames = "10;123456test16;app12345678910le26;foo1234567891011121314151612;109876543210";
	HASH_SEQ_STATUS hash_seq;
	int entryCount = 0;
	bool found = false;

	HTAB *htab = buildInuseRpnameHash(rpnames);
	assert_true(htab != NULL);

	/* Verify number of entries in hash table */
	hash_seq_init(&hash_seq, htab);
	while (hash_seq_search(&hash_seq) != NULL)
		entryCount++;
	assert_int_equal(entryCount, 4);

	/* Verify each expected restore point is present in the hash table */
	hash_search(htab, "123456test", HASH_FIND, &found);
	assert_true(found);
	hash_search(htab, "app12345678910le", HASH_FIND, &found);
	assert_true(found);
	hash_search(htab, "foo12345678910111213141516", HASH_FIND, &found);
	assert_true(found);
	hash_search(htab, "109876543210", HASH_FIND, &found);
	assert_true(found);
}

static void
test_buildInuseRpnameHash_rpnames_empty(void **state)
{
	HASH_SEQ_STATUS status;

	/* Test with empty string as input */
	HTAB *htab = buildInuseRpnameHash("");
	assert_true(htab != NULL);
	hash_seq_init(&status, htab);
	assert_true(hash_seq_search(&status) == NULL);

	/* Test with NULL imput */
	htab = buildInuseRpnameHash(NULL);
	assert_true(htab != NULL);
	hash_seq_init(&status, htab);
	assert_true(hash_seq_search(&status) == NULL);
}

static void
test_buildInuseRpnameHash_invalid_format(void **state)
{
	/* Test invalid input string without semicolon */
	const char *rpnames = "3;foo4test";
	PG_TRY();
	{
		buildInuseRpnameHash(rpnames);
		assert_false("No ereport(ERROR, ...) was called");
	}
	PG_CATCH();
	{
		ErrorData *edata;

		MemoryContextSwitchTo(exception_cxt);
		edata = CopyErrorData();

		/* Validate the expected error */
		assert_true(edata->sqlerrcode == ERRCODE_INVALID_TEXT_REPRESENTATION);
		assert_true(edata->elevel == ERROR);
		assert_string_equal(edata->message, "Unable to cleanup unused restorepoint snapshots - "
							"malformed restore point string: invalid format");
	}
	PG_END_TRY();

	/* Test invalid input string with integer overflow */
	rpnames = "999999999999999999999999999;foo";
	PG_TRY();
	{
		buildInuseRpnameHash(rpnames);
		assert_false("No ereport(ERROR, ...) was called");
	}
	PG_CATCH();
	{
		ErrorData *edata;

		MemoryContextSwitchTo(exception_cxt);
		edata = CopyErrorData();

		/* Validate the expected error */
		assert_true(edata->sqlerrcode == ERRCODE_INVALID_TEXT_REPRESENTATION);
		assert_true(edata->elevel == ERROR);
		assert_string_equal(edata->message, "Unable to cleanup unused restorepoint snapshots - "
							"malformed restore point string: invalid format");
	}
	PG_END_TRY();
}

static void
test_buildInuseRpnameHash_length_out_of_range(void **state)
{
	/* Test input string longer than MAXFNAMELEN */
	char rpnames[128];
	snprintf(rpnames, sizeof(rpnames), "%d;%s", MAXFNAMELEN + 10, "too_long_rpname");

	PG_TRY();
	{
		buildInuseRpnameHash(rpnames);
		assert_false("No ereport(ERROR, ...) was called");
	}
	PG_CATCH();
	{
		ErrorData *edata;

		MemoryContextSwitchTo(exception_cxt);
		edata = CopyErrorData();

		/* Validate the expected error */
		assert_true(edata->sqlerrcode == ERRCODE_INVALID_TEXT_REPRESENTATION);
		assert_true(edata->elevel == ERROR);
		assert_string_equal(edata->message, "Unable to cleanup unused restorepoint snapshots - "
							"malformed restore point string: length out of range");
	}
	PG_END_TRY();

	/* Test input string of length prefix as 0 */
	snprintf(rpnames, sizeof(rpnames), "%d;%s", 0, "foo");

	PG_TRY();
	{
		buildInuseRpnameHash(rpnames);
		assert_false("No ereport(ERROR, ...) was called");
	}
	PG_CATCH();
	{
		ErrorData *edata;

		MemoryContextSwitchTo(exception_cxt);
		edata = CopyErrorData();

		/* Validate the expected error */
		assert_true(edata->sqlerrcode == ERRCODE_INVALID_TEXT_REPRESENTATION);
		assert_true(edata->elevel == ERROR);
		assert_string_equal(edata->message, "Unable to cleanup unused restorepoint snapshots - "
							"malformed restore point string: length out of range");
	}
	PG_END_TRY();
}

static void
test_buildInuseRpnameHash_incomplete_name(void **state)
{
	const char *rpnames = "3;foo6;t";

	PG_TRY();
	{
		buildInuseRpnameHash(rpnames);
		assert_false("No ereport(ERROR, ...) was called");
	}
	PG_CATCH();
	{
		ErrorData *edata;

		MemoryContextSwitchTo(exception_cxt);
		edata = CopyErrorData();

		/* Validate the expected error */
		assert_true(edata->sqlerrcode == ERRCODE_INVALID_TEXT_REPRESENTATION);
		assert_true(edata->elevel == ERROR);
		assert_string_equal(edata->message, "Unable to cleanup unused restorepoint snapshots - "
							"malformed restore point string: incomplete name");
	}
	PG_END_TRY();
}

static void
test_rpnames_str_parse_multiple_entries(void **state)
{
	const char *input = "4;test3;abc5;12345";
	List *rpnames = rpnames_str_parse(input);

	assert_true(rpnames != NULL);
	assert_int_equal(list_length(rpnames), 3);

	Value *v1 = linitial(rpnames);
	Value *v2 = lsecond(rpnames);
	Value *v3 = lthird(rpnames);

	assert_string_equal(strVal(v1), "test");
	assert_string_equal(strVal(v2), "abc");
	assert_string_equal(strVal(v3), "12345");

	list_free_deep(rpnames);
}

static void
test_rpnames_str_parse_special_characters(void **state)
{
	const char *input = "3;a#@5;123$%";
	List *rpnames = rpnames_str_parse(input);

	assert_true(rpnames != NULL);
	assert_int_equal(list_length(rpnames), 2);

	Value *v1 = linitial(rpnames);
	Value *v2 = lsecond(rpnames);

	assert_string_equal(strVal(v1), "a#@");
	assert_string_equal(strVal(v2), "123$%");

	list_free_deep(rpnames);
}

static void
test_rpnames_str_parse_strtol_partial_digit(void **state)
{
	const char *input = "9b;foobar";

	PG_TRY();
	{
		rpnames_str_parse(input);
		assert_false("No ereport(ERROR, ...) was called");
	}
	PG_CATCH();
	{
		ErrorData *edata;
		MemoryContextSwitchTo(exception_cxt);
		edata = CopyErrorData();

		/* Validate the expected error */
		assert_int_equal(edata->sqlerrcode, ERRCODE_INVALID_TEXT_REPRESENTATION);
		assert_true(edata->elevel == ERROR);
		assert_string_equal(edata->message, "Unable to cleanup unused restorepoint snapshots - "
							"malformed restore point string: invalid format");
	}
	PG_END_TRY();
}

int
main(int argc, char* argv[])
{
	cmockery_parse_arguments(argc, argv);

	const UnitTest tests[] = {
		unit_test(test_KeepLogSeg),
		unit_test(test_KeepLogSeg_max_slot_wal_keep_size),
		unit_test(test_buildInuseRpnameHash_different_length_rpnames),
		unit_test(test_buildInuseRpnameHash_rpnames_with_semicolons),
		unit_test(test_buildInuseRpnameHash_rpnames_with_whitespaces),
		unit_test(test_buildInuseRpnameHash_rpnames_with_numbers),
		unit_test(test_buildInuseRpnameHash_rpnames_empty),
		unit_test(test_buildInuseRpnameHash_invalid_format),
		unit_test(test_buildInuseRpnameHash_length_out_of_range),
		unit_test(test_buildInuseRpnameHash_incomplete_name),
		unit_test(test_rpnames_str_parse_multiple_entries),
		unit_test(test_rpnames_str_parse_special_characters),
		unit_test(test_rpnames_str_parse_strtol_partial_digit)
	};

	MemoryContextInit();
	/* Create memory context to hold exception (error) data */
	exception_cxt = AllocSetContextCreate(TopMemoryContext,
										  "mock error handling context",
										  ALLOCSET_DEFAULT_MINSIZE,
										  ALLOCSET_DEFAULT_INITSIZE,
										  ALLOCSET_DEFAULT_MAXSIZE);

	return run_tests(tests);
}
