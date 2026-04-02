top_builddir = ../../../..

# Conditionally include Makefile.global only if the target is 'install' or 'uninstall'
ifneq (,$(filter install uninstall,$(MAKECMDGOALS)))
include $(top_builddir)/src/Makefile.global
endif

all: build

.DEFAULT_GOAL := all
MODULE_NAME = gpctl


.PHONY: unit integration test test-coverage
unit: TEST_PACKAGES := $(shell go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./... | grep -v ./test/integration)
unit:
	go test -race -v -count=1 $(TEST_PACKAGES) --cover -coverprofile=/tmp/coverage.out;
	@cat /tmp/coverage.out | \
	awk 'BEGIN {cov=0; stat=0;} \
	$$3!="" { cov+=($$3==1?$$2:0); stat+=$$2; } \
    END {printf("\n\ntotal coverage: %.2f%% of statements\n", (cov/stat)*100);}'

# You can override this from the command line to run tests for specific utility.
# For example, to run delete_mirrors tests: make integration UTILITY=delete_mirrors
# NOTE: If hostfile is not provided, by default it will run tests on localhost.
# NOTE: Tests that require mirrors skip automatically if the cluster has no mirrors.
#       Ensure MASTER_DATA_DIRECTORY points to a cluster with mirrors before running.
integration: UTILITY = ''
integration: TEST_PACKAGES := $(shell go list ./test/integration/... | grep -E $(UTILITY))
integration:
	go test -v -count=1 $(TEST_PACKAGES) -timeout 0 -p 1 -args -hostfile=$(FILE)

test: unit integration

test-coverage: PACKAGE_DIRS := $(shell go list ./... | grep -vE "gpctl$$|constants$$|integration")
test-coverage:
	@for dir in $(PACKAGE_DIRS); do \
		PACKAGE_NAME=$$(basename $$dir); \
		COVERAGE_PERCENTAGE=$$(go test -cover $$dir | grep coverage | grep -oE '[0-9]+(\.[0-9]+)?%'); \
		echo "$$dir: $$COVERAGE_PERCENTAGE"; \
	done
	@echo ""
	@go test --count=1 -coverprofile=/tmp/coverage_gpctl.out $(PACKAGE_DIRS) > /dev/null 2>&1; \
	cat /tmp/coverage_gpctl.out | \
	awk 'BEGIN {cov=0; stat=0;} \
	$$3!="" { cov+=($$3==1?$$2:0); stat+=$$2; } \
    END {printf("Total: %.2f%%\n", (cov/stat)*100);}'
	@echo "----------------------"
	@echo "Show HTML report with:"
	@echo "$ go tool cover -html /tmp/coverage_gpctl.out"


.PHONY: depend-dev
depend-dev: export GOBIN := $(CURDIR)/dev-bin
depend-dev: export GOFLAGS := -mod=readonly # do not update dependencies during installation
depend-dev:
	mkdir -p $(GOBIN)
	curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $(GOBIN) v2.5.0


.PHONY: lint
lint:
	@golangci-lint run --timeout 5m


LINUX_ENV := env GOOS=linux GOARCH=amd64
MAC_ENV := env GOOS=darwin GOARCH=amd64
BUILD_ENV = $($(OS)_ENV)
BUILD_FLAGS = -gcflags="all=-N -l"
.PHONY: build build_linux build_mac
build:
	$(BUILD_ENV) go build -o gpctl $(BUILD_FLAGS) github.com/greenplum-db/gpdb/gpctl/cmd/gpctl

build_linux: OS := LINUX
build_mac: OS := MAC
build_linux build_mac: build

install:
	GOBIN=$(DESTDIR)$(bindir) go install $(BUILD_FLAGS) github.com/greenplum-db/gpdb/gpctl/cmd/gpctl


# goimports supports a superset of the formatting rules gofmt supports, but
# gofmt allows custom formatting rules so we include both for now
format: PACKAGE_DIRS := $(shell go list -f '{{.Dir}}' ./...)
format:
	@goimports -l -w $(PACKAGE_DIRS)
	@gofmt -l -w $(PACKAGE_DIRS)


GOPRIVATE=github.gwd.broadcom.net/TNZ
tidy:
	GOPRIVATE=${GOPRIVATE} go mod tidy

vendor:
	GOPRIVATE=${GOPRIVATE} go mod vendor


clean:
	rm -f gpctl
	rm -rf /tmp/go-build*
	rm -rf /tmp/gexec_artifacts*


uninstall:
	rm -rf $(DESTDIR)$(bindir)/gpctl
