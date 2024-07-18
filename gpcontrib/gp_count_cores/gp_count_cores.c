#include "postgres.h"
#include "funcapi.h"
#include "utils/builtins.h"

#include <sys/stat.h>
#include <sys/sysinfo.h>


#define MAX_SYS_CPU_DEV_PATH_LEN 64
#define SYS_CPU_DEV_PATH "/sys/devices/system/cpu/cpu%d/topology/core_cpus"
#define SYS_CPU_DEV_PATH_OLD "/sys/devices/system/cpu/cpu%d/topology/thread_siblings"


PG_MODULE_MAGIC;


extern Datum get_cpu_core_string(PG_FUNCTION_ARGS);
extern Datum get_num_logical_cores(PG_FUNCTION_ARGS);

/*
 * pg_read_file in Greenplum 6 cannot read file outside DATA
 * diretory, in order to read content in /sys/devices/system/cpu
 * we implement a similar funciton here. Only database super user
 * can invoke this function. And get_cpu_core_string can only read
 * the content of SYS_CPU_DEV_PATH or SYS_CPU_DEV_PATH_OLD.
 */
PG_FUNCTION_INFO_V1(get_cpu_core_string);
Datum get_cpu_core_string(PG_FUNCTION_ARGS)
{
	int         cpu;
	FILE       *fp;
	int         bytes_to_read;
	struct stat fst;
	char       *buf;
	char        path[MAX_SYS_CPU_DEV_PATH_LEN];

	if (!superuser())
		ereport(ERROR,
				(errcode(ERRCODE_INSUFFICIENT_PRIVILEGE),
				 (errmsg("must be superuser to read cpu info"))));

	cpu = PG_GETARG_INT32(0);
	snprintf(path, MAX_SYS_CPU_DEV_PATH_LEN, SYS_CPU_DEV_PATH, cpu);

	/*
	 * Greenplum 6 support some old version Kernel Linux,
	 * core_cpus deprecated name is thread_siblings.
	 */
	if (stat(path, &fst) < 0)
	{
		snprintf(path, MAX_SYS_CPU_DEV_PATH_LEN, SYS_CPU_DEV_PATH_OLD, cpu);
		if (stat(path, &fst) < 0)
		{
			elog(ERROR, "read cpu%d (%s | %s) error",
				 cpu, SYS_CPU_DEV_PATH, SYS_CPU_DEV_PATH_OLD);
		}
	}

	bytes_to_read = fst.st_size;
	buf = (char *) palloc0(bytes_to_read+1);

	fp = fopen(path, "r");
	(void) fread(buf, 1, bytes_to_read, fp);
	if (ferror(fp))
	{
		/* should never happen */
		elog(ERROR, "reading <%s> error", path);
	}
	fclose(fp);

	PG_RETURN_TEXT_P(cstring_to_text(buf));
 }


PG_FUNCTION_INFO_V1(get_num_logical_cores);
Datum
get_num_logical_cores(PG_FUNCTION_ARGS)
{
	if (!superuser())
		ereport(ERROR,
				(errcode(ERRCODE_INSUFFICIENT_PRIVILEGE),
				 (errmsg("must be superuser to read cpu info"))));

	PG_RETURN_INT32(get_nprocs());
}
