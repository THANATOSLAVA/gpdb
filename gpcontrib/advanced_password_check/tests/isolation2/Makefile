PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)

# find the source directory of gpdb using pg_config
# because $(abs_top_srcdir) is not defined in gpdb7
ifeq ($(GP_MAJORVERSION), 7)
	makefile_global := $(dir $(PGXS))/../Makefile.global
	pg_src_dir := $(shell grep '^abs_top_srcdir' ${makefile_global} | sed 's/.*abs_top_srcdir *= *\(.*\)/\1/')
	abs_top_srcdir=$(pg_src_dir)
endif

## Build pg_isolation2_regress and install auxiliary scripts to the correct locations.
.PHONY: pg_isolation2_regress
pg_isolation2_regress:
	$(MAKE) -C $(abs_top_srcdir)/src/test/isolation2 install
ifeq (,$(wildcard ./sql_isolation_testcase.py))
# only copy the file if not exists
# On CI, we copy this file in entry.sh using root permission, doing this copy using normal user will be permission
# denied. On dev machine, we use this makefile target to get this file.
	cp $(abs_top_srcdir)/src/test/isolation2/sql_isolation_testcase.py ./
endif

.PHONY: installcheck
installcheck: pg_isolation2_regress
	$(abs_top_srcdir)/src/test/isolation2/pg_isolation2_regress --init-file=../init_file --schedule=./isolation2_schedule --load-extension=gp_inject_fault
