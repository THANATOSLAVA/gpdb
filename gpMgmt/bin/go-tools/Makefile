# Default target
.DEFAULT_GOAL := all

# Environment settings
LINUX_ENV := env GOOS=linux GOARCH=amd64
MAC_ENV := env GOOS=darwin GOARCH=amd64

# Directories
DIRS := gpservice gpctl

INSTALL_LIST := $(foreach dir, $(DIRS), $(dir).install)
FORMAT_LIST := $(foreach dir, $(DIRS), $(dir).format)
TIDY_LIST := $(foreach dir, $(DIRS), $(dir).tidy)
VENDOR_LIST := $(foreach dir, $(DIRS), $(dir).vendor)
CLEAN_LIST := $(foreach dir, $(DIRS), $(dir).clean)
UNINSTALL_LIST := $(foreach dir, $(DIRS), $(dir).uninstall)
DEPEND_DEV_LIST := $(foreach dir, $(DIRS), $(dir).depend-dev)

# Phony targets
.PHONY: all unit integration test-coverage depend-dev lint build build_linux build_mac proto cert install format tidy vendor pipeline clean uninstall $(DIRS) $(INSTALL_LIST) $(FORMAT_LIST) $(CLEAN_LIST) $(UNINSTALL_LIST) $(DEPEND_DEV_LIST)

# Default target
all: $(DIRS)

# Unit tests
unit:
	@$(foreach dir, $(DIRS), $(MAKE) -C $(dir) unit || exit 1;)

# Integration tests
# Usage: make integration PACKAGE=gpservice UTILITY=delete FILE=/path/to/hostfile
#        make integration PACKAGE=gpctl UTILITY=delete_mirrors FILE=/path/to/hostfile
integration: PACKAGE = gpservice
integration: UTILITY = '""'
integration:
	@$(MAKE) -C $(PACKAGE) integration UTILITY=$(UTILITY) FILE=$(FILE)

# Test coverage
test-coverage:
	@$(foreach dir, $(DIRS), echo "Coverage for $(dir)" && $(MAKE) -C $(dir) test-coverage || exit 1;)

# Linting
lint:
	@$(foreach dir, $(DIRS), $(MAKE) -C $(dir) lint || exit 1;)

# Building
build: all

build_linux:
	@$(foreach dir, $(DIRS), $(MAKE) -C $(dir) build_linux;)

build_mac:
	@$(foreach dir, $(DIRS), $(MAKE) -C $(dir) build_mac;)

# Proto generation
proto:
	@$(MAKE) -C gpservice proto

# Certificate generation
cert:
	@$(MAKE) -C gpservice cert

$(DIRS):
	$(MAKE) -C $@

$(INSTALL_LIST) \
$(FORMAT_LIST) \
$(TIDY_LIST) \
$(VENDOR_LIST) \
$(CLEAN_LIST) \
$(UNINSTALL_LIST) \
$(DEPEND_DEV_LIST):
	@$(MAKE) -C $(basename $@) $(lastword $(subst ., ,$@))

# Dependencies for development
depend-dev: $(DEPEND_DEV_LIST)

install: $(INSTALL_LIST)
format: $(FORMAT_LIST)
tidy: $(TIDY_LIST)
vendor: $(VENDOR_LIST)
clean: $(CLEAN_LIST)
uninstall: $(UNINSTALL_LIST)

# Pipeline
GIT_BRANCH ?= $(shell git rev-parse --abbrev-ref HEAD)
GIT_REMOTE ?= git@github.com:greenplum-db/gpdb.git
PIPELINE_NAME ?= gpdb-dev-$(shell git rev-parse --abbrev-ref HEAD | tr '/' '-')
pipeline:
	fly -t dev set-pipeline -p $(PIPELINE_NAME) \
		-c ci/pipelines/pipeline.yml \
		-l ../../../concourse/vars/common_prod.yml \
		-l ../../../concourse/vars/common_dev.yml \
		-v gpdb-git-remote=$(GIT_REMOTE) \
		-v gpdb-git-branch=$(GIT_BRANCH) \
		-v pipeline-name=$(PIPELINE_NAME)

check_gphome_set:
ifndef GPHOME
	$(error Environment variable GPHOME is not set, please set GPHOME or source greenplum_path.sh)
endif
