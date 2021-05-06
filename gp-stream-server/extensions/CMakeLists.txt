# CMakeLists for build gpss extension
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

if(NOT GPSS_DEP_BASE_DIR)
    # 3rdparty dependencies path
    set(GPSS_DEP_BASE_DIR ${CMAKE_CURRENT_BINARY_DIR}/3rdparties)
    # the 3rdparties will be built automatically only if this is ON
    set(dep_AUTO_BUILD ON)
endif()
set(dep_INCLUDE_DIR ${GPSS_DEP_BASE_DIR}/include)
set(dep_LIB_DIR ${GPSS_DEP_BASE_DIR}/lib)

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
    gpss.control
    DESTINATION "${PG_SHARE_DIR}/extension"
)
install (
    FILES gpss.gpdb${GP_MAJOR_VERSION}.sql
    RENAME gpss--1.0.sql
    DESTINATION "${PG_SHARE_DIR}/extension")

install (
    FILES
    dataflow.control
    DESTINATION "${PG_SHARE_DIR}/extension"
)
install (
    FILES dataflow.gpdb${GP_MAJOR_VERSION}.sql
    RENAME dataflow--1.0.sql
    DESTINATION "${PG_SHARE_DIR}/extension")
# Build the custom formatter example. It is not part of the release but it is
# needed for regress testing.
add_library(customfmt_example  SHARED
    customfmt_example/customfmt.c)
set_target_properties(customfmt_example
    PROPERTIES
    OUTPUT_NAME "customfmt_example"
    PREFIX ""
    C_STANDARD 99)
install (
    TARGETS customfmt_example
    DESTINATION "${PG_PKG_LIB_DIR}")
