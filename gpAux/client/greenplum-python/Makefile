greenplum_python_dir := $(shell dirname $(realpath $(firstword $(MAKEFILE_LIST))))

top_builddir = ../../..
include $(top_builddir)/src/Makefile.global

all: install

.PHONY: install
install:
	$(MKDIR_P) $(DESTDIR)$(libdir)/python/greenplumpython
	$(MKDIR_P) $(DESTDIR)$(libdir)/python/greenplumpython/builtins
	$(MKDIR_P) $(DESTDIR)$(libdir)/python/greenplumpython/dill
	$(MKDIR_P) $(DESTDIR)$(libdir)/python/greenplumpython/experimental
	$(MKDIR_P) $(DESTDIR)$(libdir)/python/greenplumpython/pandas
	@for item in $$(find $(greenplum_python_dir)/greenplumpython -type f | grep -v pycache); do \
		$(INSTALL_DATA) $${item} $(DESTDIR)$(libdir)/python/greenplumpython/$${item#$(greenplum_python_dir)/greenplumpython/}; \
	done
