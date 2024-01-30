TAP_TESTS = 1

PG_CONFIG = pg_config
PGXS := $(shell $(PG_CONFIG) --pgxs)
include $(PGXS)

.PHONY: create_expected
create_expected:
	rm -rf regress/expected
	rm -rf regress/schedule
    ifneq ($(GP_MAJORVERSION),)
    ifeq ($(GP_MAJORVERSION), 7)
	ln -s expected7 regress/expected
	ln -s gp7_schedule regress/schedule
    else
	ln -s expected6 regress/expected
	ln -s gp6_schedule regress/schedule
    endif
    else
# postgres 12 use output from greenplum 7
	ln -s expected7 regress/expected
	ln -s pg12_schedule regress/schedule
    endif

.PHONY: installcheck-regress
installcheck-regress:
	$(MAKE) -C regress installcheck

.PHONY: password_tap_test
password_tap_test:
	$(prove_installcheck)

## Check whether we are able to run isolation2 tests.
## If the gp_inject_fault extension is not enabled, we emit a warning message for that.
.PHONY: installcheck-isolation2
installcheck-isolation2:
ifneq (,$(findstring '--enable-debug-extensions',$(shell pg_config --configure)))
	$(MAKE) -C isolation2 installcheck
else
	@echo -e "\033[0;33mThe gp_inject_fault extension is not enabled in the current build of Greenplum, isolation2 tests will not run."
	@echo -e "To enable gp_inject_fault extension, append --enable-debug-extensions option to ./configure\033[0m"
endif
