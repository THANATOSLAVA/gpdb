top_builddir = ../../../..

# Conditionally include Makefile.global only if the target is 'install' or 'uninstall'
ifneq (,$(filter install uninstall,$(MAKECMDGOALS)))
include $(top_builddir)/src/Makefile.global
endif

all: build

.DEFAULT_GOAL := all
MODULE_NAME = gpservice


.PHONY: unit integration test test-coverage
unit: TEST_PACKAGES := $(shell go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./... | grep -v ./test/integration)
unit:
	go test -race -v -count=1 $(TEST_PACKAGES) --cover -coverprofile=/tmp/coverage.out;
	@cat /tmp/coverage.out | \
	awk 'BEGIN {cov=0; stat=0;} \
	$$3!="" { cov+=($$3==1?$$2:0); stat+=$$2; } \
    END {printf("\n\ntotal coverage: %.2f%% of statements\n", (cov/stat)*100);}'

# You can override this from the command line to run tests for specific utility.
# For example, to run start related tests: make integration UTILITY=start
# NOTE: If hostfile is not provided, by default it will run tests on localhost.
integration: UTILITY = ''
integration: TEST_PACKAGES := $(shell go list ./test/integration/... | grep -E $(UTILITY))
integration:
	go test -v -count=1 $(TEST_PACKAGES) -timeout 0 -p 1 -args -hostfile=$(FILE)

test: unit integration

test-coverage: PACKAGE_DIRS := $(shell go list ./... | grep -vE "gpservice$$|constants$$|testutils|idl$$|integration")
test-coverage:
	@for dir in $(PACKAGE_DIRS); do \
		PACKAGE_NAME=$$(basename $$dir); \
		COVERAGE_PERCENTAGE=$$(go test -cover $$dir | grep coverage | grep -oE '[0-9]+(\.[0-9]+)?%'); \
		echo "$$dir: $$COVERAGE_PERCENTAGE"; \
	done
	@echo ""
	@go test --count=1 -coverprofile=/tmp/coverage_gpservice.out $(PACKAGE_DIRS) > /dev/null 2>&1; \
	cat /tmp/coverage_gpservice.out | \
	awk 'BEGIN {cov=0; stat=0;} \
	$$3!="" { cov+=($$3==1?$$2:0); stat+=$$2; } \
    END {printf("Total: %.2f%%\n", (cov/stat)*100);}'
	@echo "----------------------"
	@echo "Show HTML report with:"
	@echo "$ go tool cover -html /tmp/coverage_gpservice.out"


.PHONY: depend-dev
depend-dev: export GOBIN := $(CURDIR)/dev-bin
depend-dev: export GOFLAGS := -mod=readonly # do not update dependencies during installation
depend-dev:
	mkdir -p $(GOBIN)
	go install github.com/golang/protobuf/protoc-gen-go@v1.3.2
	go install github.com/golang/mock/mockgen@v1.6.0
	curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $(GOBIN) v2.5.0


.PHONY: lint
lint:
	@golangci-lint run --timeout 5m


LINUX_ENV := env GOOS=linux GOARCH=amd64
MAC_ENV := env GOOS=darwin GOARCH=amd64
BUILD_ENV = $($(OS)_ENV)
BUILD_FLAGS = -gcflags="all=-N -l"
PG_GO_FILES := $(wildcard idl/*.pb.go)
.PHONY: build build_linux build_mac
build:
	@if [ -z "$(PG_GO_FILES)" ]; then \
		$(MAKE) proto; \
	fi

	$(BUILD_ENV) go build -o gpservice $(BUILD_FLAGS) github.com/greenplum-db/gpdb/gpservice/cmd/gpservice

build_linux: OS := LINUX
build_mac: OS := MAC
build_linux build_mac: build


proto:
	go generate ./idl


cert:
	./generate_test_tls_certificates.sh `hostname`


install: build
	GOBIN=$(DESTDIR)$(bindir) go install $(BUILD_FLAGS) github.com/greenplum-db/gpdb/gpservice/cmd/gpservice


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
	rm -f gpservice
	rm -f ./idl/*.pb.go
	rm -rf ./certificates
	rm -rf /tmp/go-build*
	rm -rf /tmp/gexec_artifacts*


uninstall:
	rm -rf $(DESTDIR)$(bindir)/gpservice


