SHELL=/bin/bash
all: gppkg

PGXS := $(shell pg_config --pgxs)
include $(PGXS)
ifndef APC_VERSION
	APC_VERSION=0.0
endif
ifndef APC_RELEASE
	APC_RELEASE=0
endif

OS=$(shell cat /etc/redhat-release | sed s/.*release\ // | sed s/\ .*// | awk -F '.' '{print $$1}' )
ARCH=$(shell uname -p)

APC_DIR=$(shell cd .. && pwd)
include $(APC_DIR)/gppkg/release.mk

GPPKG_VERSION=$(APC_VERSION).$(APC_RELEASE)
APC_RPM_FLAGS="--define 'apc_dir $(APC_DIR)' --define 'apc_ver $(APC_VERSION)' --define 'apc_rel $(APC_RELEASE)'"
APC_RPM=advanced_password_check-$(APC_VERSION)-$(APC_RELEASE).$(ARCH).rpm
APC_GPPKG=advanced_password_check-$(GPPKG_VERSION)-rhel$(OS)-$(ARCH).gppkg

TARGET_GPPKG=$(APC_GPPKG)
EXTRA_CLEAN+=$(APC_RPM) $(APC_GPPKG)
test:
	@echo "TEST OSS $(OS).";

#
# Generic rules to build gppkgs included here
#
include gppkg.mk

.PHONY: gppkg
gppkg: 
	PATH=$(INSTLOC)/bin:$(PATH) $(MAKE) $(APC_RPM) RPM_FLAGS=$(APC_RPM_FLAGS)
	$(MAKE) $(APC_GPPKG) MAIN_RPM=$(APC_RPM)

.PHONY: cleanall
cleanall: clean
	rm -rf BUILDROOT
	rm -rf SOURCES
	rm -rf SRPMS
	rm -rf $(APC_RPM)
	rm -rf $(APC_GPPKG)