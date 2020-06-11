# CMakeLists for build gpss extension
#
# Variables:
#
# PG_CONFIG -
# the path to the pg_config executable to be used. this determines the
# gpdb version to be built with.
# GP_MAJOR_VERSION - the major version parsed from gpdb source
# GPSS_VERSION - the version of gpss to be built
# GPSS_DEP_BASE_DIR -
# the prefix directory of the dependencies libs. If GPSS_DEP_BASE_DIR
# is specified, the gpss won't add the 3rdparties as the dependency.
# Instead, it will just include GPSS_DEP_BASE_DIR/include and link with
# GPSS_DEP_BASE_DIR/lib. Although the individual 3rdparty can still
# be built through its target.
# PG_BIN_DIR - location of user executables
# PG_INCLUDE_DIR - location of C header files of the client
# PG_INCLUDE_DIR_SERVER - location of C header files for the server
# PG_LIBS - LIBS value used when PostgreSQL was built
# PG_LIB_DIR - location of object code libraries
# PG_PKG_LIB_DIR - location of dynamically loadable modules
# PG_SHARE_DIR - location of architecture-independent support files
# PG_PGXS - location of extension makefile
# PG_CPP_FLAGS - CPPFLAGS value used when PostgreSQL was built
# PG_C_FLAGS - CFLAGS value used when PostgreSQL was built
# PG_LD_FLAGS - LDFLAGS value used when PostgreSQL was built
#
# Targets:
# all - build extension dynamic libraries
# install - install the extension to gpdb directory
# installcheck - run all regress tests
# installcheck_xxx - run specific regress tests
# gen_test_data - generate test data for regress tests
# gen_test_data_xxx - generate specific test data

cmake_minimum_required(VERSION 3.13)
project(gpss-extension)
include(${CMAKE_ROOT}/Modules/ExternalProject.cmake)
include(Regress.cmake)
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

# TODO: Those variables should be set by an independent cmake file. Maybe gpdb.cmake?
# Use pg_config to detect postgres dependencies
find_program(PG_CONFIG pg_config)
if(PG_CONFIG)
    message(STATUS "Use '${PG_CONFIG}'")
else()
    message(FATAL_ERROR "Unable to find 'pg_config'")
endif()
exec_program(${PG_CONFIG} ARGS --includedir OUTPUT_VARIABLE PG_INCLUDE_DIR)
exec_program(${PG_CONFIG} ARGS --includedir-server OUTPUT_VARIABLE PG_INCLUDE_DIR_SERVER)
exec_program(${PG_CONFIG} ARGS --pkglibdir OUTPUT_VARIABLE PG_PKG_LIB_DIR)
exec_program(${PG_CONFIG} ARGS --sharedir OUTPUT_VARIABLE PG_SHARE_DIR)
exec_program(${PG_CONFIG} ARGS --bindir OUTPUT_VARIABLE PG_BIN_DIR)
exec_program(${PG_CONFIG} ARGS --cppflags OUTPUT_VARIABLE PG_CPP_FLAGS)
exec_program(${PG_CONFIG} ARGS --cflags OUTPUT_VARIABLE PG_C_FLAGS)
exec_program(${PG_CONFIG} ARGS --ldflags OUTPUT_VARIABLE PG_LD_FLAGS)
exec_program(${PG_CONFIG} ARGS --libs OUTPUT_VARIABLE PG_LIBS)
exec_program(${PG_CONFIG} ARGS --libdir OUTPUT_VARIABLE PG_LIB_DIR)
exec_program(${PG_CONFIG} ARGS --pgxs OUTPUT_VARIABLE PG_PGXS)

# Get the GP_MAJOR_VERSION from header
file(READ ${PG_INCLUDE_DIR}/pg_config.h config_header)
string(REGEX MATCH "#define *GP_MAJORVERSION *\"[0-9]+\"" macrodef "${config_header}")
string(REGEX MATCH "[0-9]+" GP_MAJOR_VERSION "${macrodef}")
if (GP_MAJOR_VERSION)
    message(STATUS "Build extension for GPDB ${GP_MAJOR_VERSION}")
else()
    message(FATAL_ERROR "Cannot read GP_MAJORVERSION from '${PG_INCLUDE_DIR}/pg_config.h'")
endif()


if(NOT GPSS_DEP_BASE_DIR)
    # 3rdparty dependencies path
    set(GPSS_DEP_BASE_DIR ${CMAKE_CURRENT_BINARY_DIR}/3rdparties)
    # the 3rdparties will be built automatically only if this is ON
    set(dep_AUTO_BUILD ON)
endif()
set(dep_INCLUDE_DIR ${GPSS_DEP_BASE_DIR}/include)
set(dep_LIB_DIR ${GPSS_DEP_BASE_DIR}/lib)
add_subdirectory(../3rdparties
    ${CMAKE_CURRENT_BINARY_DIR}/dep_build
    EXCLUDE_FROM_ALL)

# Other needed libs. We don't build those libraries into extension
# so file mostly because of license issues. But they are required
# at run time.
find_package(LibLZMA REQUIRED)

# Export some vars to the parent cmake.
set(GP_MAJOR_VERSION ${GP_MAJOR_VERSION} PARENT_SCOPE)
set(PG_LIB_DIR ${PG_LIB_DIR} PARENT_SCOPE)

# Get the version from git repo tags
if (NOT GPSS_VERSION)
    exec_program(git
        ARGS describe --abbrev=0 --tags
        OUTPUT_VARIABLE GPSS_VERSION)
endif()
set(CMAKE_C_FLAGS
    "${CMAKE_C_FLAGS} '-DGPFMT_VERSION=\"${GPSS_VERSION}\"'")

# Global build configs
# Set include directories for all sub-projects
include_directories (${PG_INCLUDE_DIR_SERVER})
# Set link flags for all sub-projects
set(CMAKE_SHARED_LINKER_FLAGS "${PG_LD_FLAGS}")

# phony installcheck target
# Sub regress tests will be added to this target
add_custom_target(installcheck
    COMMENT "Running regress tests")

# phony gen_test_data target
# Sub regress test data generating will be added to this target
# The sub target should be named as gen_test_data_xxx
add_custom_target(gen_test_data
    COMMENT "Generating test data for regress tests")

# Build so files
add_subdirectory(common)
add_subdirectory(protobuf_fmt)
add_subdirectory(gpfmt_gpss)

# Install extension config files
install (
    FILES
    gpss--1.0.sql
    gpss.control
    DESTINATION "${PG_SHARE_DIR}/extension"
)
