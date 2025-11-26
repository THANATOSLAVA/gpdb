# CMakeLists for building gpss/gpsscli/gpkafka
# Building golang executables with cmake is pointless usually. But we have a
# native dependency (rdkafka) for the golang programs. So use cmake to handle
# the build, also it makes packaging easily (rpm, deb).
cmake_minimum_required(VERSION 3.13)
project(gpss)
include(${CMAKE_ROOT}/Modules/ExternalProject.cmake)
include(${CMAKE_CURRENT_SOURCE_DIR}/cmake/Distro.cmake)
include(${CMAKE_CURRENT_SOURCE_DIR}/cmake/Ginkgo.cmake)
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

# Set the GOFLAGS environment variable for all subsequent commands
set(ENV{GOFLAGS} "-trimpath")

# When build the gpss, the previous build system will try to link to the gpdb5's
# libssl.so and libcrypto.so instead of using system's. And it doesn't seem to
# be necessary. Even for the gpdb5, gpss can totally work with system's libssl.
# NOTE!: With/without the options, to pass the kafkaload/ssl_test, you always
# need to have LD_LIBRARY_PATH=<system_lib>:<greenplum_lib> where system_lib
# has to be in front of greenplums. That makes shipping the two greenplum libs
# meaningless.
option(USE_GPDB_SSL "link with libssl.so/libcrypto.so/libkrb5.so in $GPHOME/lib" OFF)
option(BUILD_EXTENSION "disable extension build by setting this to 'OFF'" ON)
option(WITH_SASL "build with libsasl2" ON)
set(COVERAGE_OUTPUT_DIR "/tmp/gpss_cov" CACHE STRING "The directory of coverage report to be stored in")

if (NOT GPSS_DEP_BASE_DIR)
    # 3rdparty dependencies path
    set(GPSS_DEP_BASE_DIR ${CMAKE_CURRENT_BINARY_DIR}/3rdparties)
    # the 3rdparties will be built automatically only if this is ON
    set(dep_AUTO_BUILD ON)
endif()
set(dep_INCLUDE_DIR ${GPSS_DEP_BASE_DIR}/include)
set(dep_LIB_DIR ${GPSS_DEP_BASE_DIR}/lib)
set(pkg_CONFIG_PATH $ENV{PKG_CONFIG_PATH}:${dep_LIB_DIR}/pkgconfig)

# Get the version from git repo tags
if (NOT GPSS_VERSION)
    exec_program(${CMAKE_CURRENT_SOURCE_DIR}/getversion
        OUTPUT_VARIABLE GPSS_VERSION)
endif()
set(GO_LD_FLAGS ${GO_LD_FLAGS}
    -X \"github.com/pivotal/gp-stream-server/version.Version=${GPSS_VERSION}\")

add_subdirectory(3rdparties
    ${CMAKE_CURRENT_BINARY_DIR}/dep_build
    EXCLUDE_FROM_ALL)
# Add extension project
if (BUILD_EXTENSION)
    include(${CMAKE_CURRENT_SOURCE_DIR}/cmake/Gpdb.cmake)
    add_subdirectory(${CMAKE_CURRENT_SOURCE_DIR}/extensions
        EXCLUDE_FROM_ALL)
endif()

# If librdkafka is static linked. -ldl and -lm is necessary for linking.
# set(CGO_LD_FLAGS -ldl -lm)
# If PG_LIB_DIR exists, check for libssl.so and libcrypt.so.
# GPDB5 ships those two so files unfortunately, which are different from the system's.
# That causes gpss failure whenever using functions from openssl. (e.g.: kerberos)
if(USE_GPDB_SSL AND DEFINED PG_LIB_DIR)
    if(EXISTS ${PG_LIB_DIR}/libssl.so AND EXISTS ${PG_LIB_DIR}/libcrypto.so)
        set(CGO_LD_FLAGS ${CGO_LD_FLAGS} -L${PG_LIB_DIR})
        message(STATUS "Build gpss with 'libssl.so' and 'libcrypto.so' under ${PG_LIB_DIR}/lib.")
    else()
        message(WARNING "'USE_GPDB_SSL' is true, but 'libssl.so' or 'libcrypto.so' cannot
        be found in directory '${PG_LIB_DIR}/lib'. You can ignore this message if it is built for
        gpdb6+ which uses the system's for those so libraries.")
    endif()
elseif(USE_GPDB_SSL AND NOT DEFINED PG_LIB_DIR)
    message(FATAL_ERROR "'USE_GPDB_SSL' is true, but 'PG_LIB_DIR' is not defined.
    Forget to source 'greenplum_path.sh' or missing '-DPG_CONFIG=<path_to_pg_config>?")
else()
    message(STATUS "Build gpss with system 'libssl.so' and 'libcrypto.so'.")
endif()

# gpss
add_custom_target(gpss ALL
    COMMAND
    PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
    CGO_LDFLAGS="${CGO_LD_FLAGS}"
    go build -ldflags '${GO_LD_FLAGS}' -o gpss ${CMAKE_CURRENT_SOURCE_DIR}/entry/gpss
    BYPRODUCTS gpss
    DEPENDS librdkafka)

# gpsscli
add_custom_target(gpsscli ALL
    COMMAND
    PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
    CGO_LDFLAGS="${CGO_LD_FLAGS}"
    go build -ldflags '${GO_LD_FLAGS}' -o gpsscli ${CMAKE_CURRENT_SOURCE_DIR}/entry/gpsscli
    BYPRODUCTS gpsscli
    DEPENDS librdkafka)

# gpkafka
add_custom_target(gpkafka ALL
    COMMAND
    PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
    CGO_LDFLAGS="${CGO_LD_FLAGS}"
    go build -ldflags '${GO_LD_FLAGS}' -o gpkafka ${CMAKE_CURRENT_SOURCE_DIR}/entry/gpkafka
    BYPRODUCTS gpkafka
    DEPENDS librdkafka)

# plugin
add_custom_target(plugin ALL
    COMMAND
    PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
    CGO_LDFLAGS="${CGO_LD_FLAGS}"
    go build -ldflags '${GO_LD_FLAGS}' -buildmode=plugin -o simple-transformer.so ${CMAKE_CURRENT_SOURCE_DIR}/plugin/plugins/simple_transformer.go
    BYPRODUCTS plugin)

# gpss.test
add_custom_target(gpss.test ALL
    COMMAND
    PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
    CGO_LDFLAGS="${CGO_LD_FLAGS}"
    go test -c -covermode=atomic -coverpkg ${CMAKE_CURRENT_SOURCE_DIR}/... -ldflags '${GO_LD_FLAGS}' -race -o gpss.test ${CMAKE_CURRENT_SOURCE_DIR}/entry/gpss/
    BYPRODUCTS gpss.test
    DEPENDS librdkafka)

# Copy executables for e2e tests.
add_custom_target(install_test
    COMMAND
    ${CMAKE_COMMAND} -E copy
    "${CMAKE_CURRENT_BINARY_DIR}/gpss"
    "${CMAKE_CURRENT_BINARY_DIR}/gpss.test"
    "${CMAKE_CURRENT_BINARY_DIR}/gpsscli"
    "${CMAKE_CURRENT_BINARY_DIR}/gpkafka"
    "${CMAKE_CURRENT_BINARY_DIR}/simple-transformer.so"
    "${CMAKE_CURRENT_SOURCE_DIR}/"
    DEPENDS gpss gpsscli gpkafka gpss.test plugin
    COMMENT "Install gpss executables to the source directory for end2end tests.")

# lint
add_custom_target(lint
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMAND
    PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
    CGO_LDFLAGS="${CGO_LD_FLAGS}"
    golangci-lint run --timeout=5m
    DEPENDS librdkafka)

# tests
# NOTE: Tests in kafkaload dir are legacy tests. Eventually they will be moved into our new
# tests directories.

# TLDR: GPDB5 ships its own version of kerberos and libsal which causes a tremendous chaos
# on every distribution.
# NOTE: librdkafka needs to call system 'kinit' which is linked with system's libkrb5.so.
# But the gpdb5 shipped a different version of the so file which fails the kinit call
# if greenplum_path.sh has been just sourced. There is no better way to solve this dependency
# issue unless gpdb5 removed this redundant dependency. For the ETL setup, this wouldn't be a
# problem. But with gpdb installed along with gpss, to use the kerberos, user has to make sure
# gpss can find the system's libkrb5.so before the gpdb5's.
# Also on centos7, libsasl2.so.3 is used, which have a dependency on systme libkrb5. And that
# conflicts with gpdb5's version.
# On centos7, without /lib64, cyrus-sasl-gssapi cannot be found for libsasl2 as a plugin.
# On centos6, libsasl2.so.2 is used, which doesn't have a dependency on libkrb5
set(kerberos_LD_LIB_PATH "")
if ((DEFINED GP_MAJOR_VERSION) AND
    (${GP_MAJOR_VERSION} EQUAL 5) AND
    (${DISTRO_NAME} STREQUAL "centos7"))
    set(kerberos_LD_LIB_PATH "/lib64")
endif()
# Unit tests and code coverage check
GinkgoTarget_Add(unittest
    ENV_ARGS
    PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
    LD_LIBRARY_PATH=${dep_LIB_DIR}:$ENV{LD_LIBRARY_PATH}
    GPSS_SRC_PATH=${CMAKE_CURRENT_SOURCE_DIR}
    COVERAGE_DIR
    ${COVERAGE_OUTPUT_DIR}
    ARGS -v -race
    TEST_DIRS
    cmd/cli
    cmd/e2e/testutil
    common
    common/jobconfig
    common/jobconfig/dataconfig
    common/jobconfig/fileconfig
    common/jobconfig/s3config
    common/jobconfig/kafkaconfig
    common/jobconfig/shared
    cluster
    parse
    plugin
    manager
    server/controller
    server/engine/executor
    server/engine/ext
    server/format
    server/loader/common
    server/loader/fileload
    server/loader/kafkaload
    server/loader/rabbitmq
    server/loader/s3load
    services
    event
    listener
    utils/flow
    utils/gpfdist
    utils/util
    utils/trigger
    utils/exttable)
# The coverage target fails if the code coverage doesn't exceed our standard
add_custom_target(coverage
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMAND
    ${CMAKE_CURRENT_SOURCE_DIR}/concourse/scripts/check_coverage.sh "${COVERAGE_OUTPUT_DIR}" "${CMAKE_CURRENT_SOURCE_DIR}/.cov_threshold"
    DEPENDS unittest)
# Generage the coverage threshold file .cov_threshold in the root project dir.
add_custom_target(gen_coverage_threshold
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMAND
    ${CMAKE_CURRENT_SOURCE_DIR}/concourse/scripts/check_coverage.sh "${COVERAGE_OUTPUT_DIR}" "${CMAKE_CURRENT_SOURCE_DIR}/.cov_threshold" 1
    DEPENDS unittest)

# End to End tests
GinkgoTarget_Add(e2etest_kafkaload
    SUB_TARGET_NAME kafkaload_end2end_loader_test_cli
    ENV_ARGS
    PATH=${PG_BIN_DIR}:$ENV{PATH}
    GPHOME=${PG_HOME}
    PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
    LD_LIBRARY_PATH=${dep_LIB_DIR}:$ENV{LD_LIBRARY_PATH}
    ARGS -v --failFast -- -type=cli
    TEST_DIRS
    kafkaload/end2end/loader_test)
GinkgoTarget_Add(e2etest_kafkaload
    ENV_ARGS
    PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
    LD_LIBRARY_PATH=${dep_LIB_DIR}:$ENV{LD_LIBRARY_PATH}
    PATH=${CMAKE_CURRENT_SOURCE_DIR}/extensions/gpfmt_gpss/regress/avro_fmt:${PG_BIN_DIR}:$ENV{PATH}
    GPHOME=${PG_HOME}
    ARGS -v --failFast
    TEST_DIRS
    kafkaload/gpss_config_end2end
    kafkaload/end2end/cli
    kafkaload/end2end/command_test
    kafkaload/end2end/formatter_test
    kafkaload/end2end/gpss_config_test
    kafkaload/end2end/loader_test
    kafkaload/end2end/debug_server_test)
GinkgoTarget_Add(e2etest_kafkaload
    ENV_ARGS
    PATH=${PG_BIN_DIR}:$ENV{PATH}
    PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
    LD_LIBRARY_PATH=${kerberos_LD_LIB_PATH}:${dep_LIB_DIR}:$ENV{LD_LIBRARY_PATH}
    ARGS -v --failFast
    TEST_DIRS
    kafkaload/end2end/ssl_test)


if ((${DISTRO_NAME} STREQUAL "centos7") OR (${DISTRO_NAME} STREQUAL "centos8") OR (${DISTRO_NAME} STREQUAL "rocky8"))
    GinkgoTarget_Add(e2etest_rabbitmq_job
        ENV_ARGS
        PATH=${PG_BIN_DIR}:$ENV{PATH}
        PKG_CONFIG_PATH=${pkg_CONFIG_PATH}
        LD_LIBRARY_PATH=${kerberos_LD_LIB_PATH}:${dep_LIB_DIR}:$ENV{LD_LIBRARY_PATH}
        ARGS -v
        TEST_DIRS
        cmd/e2e/rabbitmq)
else()
    message(STATUS "No rabbitmq support on the system. distro_name is ${DISTRO_NAME}")
endif()

include(${CMAKE_CURRENT_SOURCE_DIR}/gppkg/Pack.cmake)

message(STATUS "Dependency libaries will be installed to '${dep_LIB_DIR}'.")
message(STATUS "You may need to call 'export LD_LIBRARY_PATH=${dep_LIB_DIR}:$LD_LIBRARY_PATH' to make them visible.")
