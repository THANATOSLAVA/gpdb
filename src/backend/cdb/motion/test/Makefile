subdir=src/backend/cdb/motion
top_builddir=../../../../..
include $(top_builddir)/src/Makefile.global

TARGETS=cdb_interconnect_self_pipe

include $(top_builddir)/src/backend/mock.mk

cdb_interconnect_self_pipe.t: EXCL_OBJS += src/backend/cdb/motion/ic_udpifc.o
