cmake_minimum_required(VERSION 3.18)

project(timestamp9)

if(NOT CMAKE_BUILD_TYPE)
  message(STATUS "Setting build type to 'Debug' as none was specified.")
  set(CMAKE_BUILD_TYPE "Debug" CACHE
      STRING "Choose the type of build." FORCE)
endif()

# generate 'compile_commands.json'
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

# Retrieve repository information
include(${CMAKE_CURRENT_SOURCE_DIR}/cmake/Git.cmake)
GitHash_Get(TIMESTAMP9_GIT_HASH)

include(${CMAKE_CURRENT_SOURCE_DIR}/cmake/Gpdb.cmake)


# set include directories for all sub-projects
include_directories(${PG_INCLUDE_DIR_SERVER})
include_directories(${PG_INCLUDE_DIR}) # for libpq
# Overwrite the default build type flags set by cmake.
# We don't want the '-O3 -DNDEBUG' from cmake. Instead, those will be set by the CFLAGS from pg_config.
# And, the good news is, GPDB release always have '-g'.
set(CMAKE_C_FLAGS_RELEASE "" CACHE
    STRING "Flags for RELEASE build" FORCE)
set(CMAKE_C_FLAGS_DEBUG "-DTIMESTAMP9_DEBUG"
    CACHE STRING "Flags for DEBUG build" FORCE)
# set link flags for all sub-projects
set(CMAKE_MODULE_LINKER_FLAGS "${PG_LD_FLAGS}")
if (APPLE)
    set(CMAKE_MODULE_LINKER_FLAGS "${CMAKE_MODULE_LINKER_FLAGS} -bundle_loader ${PG_BIN_DIR}/postgres")
endif()
# set c and ld flags for all projects
set(CMAKE_C_FLAGS "${CMAKE_C_FLAGS} ${PG_C_FLAGS}")

# generate version
if(NOT DEFINED TIMESTAMP9_VERSION)
  file(STRINGS VERSION TIMESTAMP9_VERSION)
endif()

string(REGEX REPLACE "^([0-9]+).[0-9]+.[0-9]+-.*$" "\\1" TIMESTAMP9_MAJOR_VERSION ${TIMESTAMP9_VERSION})
string(REGEX REPLACE "^[0-9]+.([0-9]+).[0-9]+-.*$" "\\1" TIMESTAMP9_MINOR_VERSION ${TIMESTAMP9_VERSION})
string(REGEX REPLACE "^[0-9]+.[0-9]+.([0-9]+)-.*$" "\\1" TIMESTAMP9_PATCH_VERSION ${TIMESTAMP9_VERSION})
string(REGEX REPLACE "^[0-9]+.[0-9]+.[0-9]+-([0-9]+).*$" "\\1" TIMESTAMP9_BUILD_NUM ${TIMESTAMP9_VERSION})

set(TIMESTAMP9_BINARY_NAME "timestamp9")

add_compile_definitions(
  TIMESTAMP9_VERSION="${TIMESTAMP9_VERSION}"
  TIMESTAMP9_MAJOR_VERSION=${TIMESTAMP9_MAJOR_VERSION}
  TIMESTAMP9_MINOR_VERSION=${TIMESTAMP9_MINOR_VERSION}
  TIMESTAMP9_PATCH_VERSION=${TIMESTAMP9_PATCH_VERSION}
  TIMESTAMP9_BUILD_NUM=${TIMESTAMP9_BUILD_NUM}
  TIMESTAMP9_BINARY_NAME="${TIMESTAMP9_BINARY_NAME}")

configure_file(
  ${CMAKE_CURRENT_SOURCE_DIR}/timestamp9.control
  ${CMAKE_BINARY_DIR}/timestamp9.control
  @ONLY
)

list(
  APPEND
  CONTROL_FILE
  ${CMAKE_BINARY_DIR}/timestamp9.control)

add_subdirectory(src)

if(CMAKE_INSTALL_PREFIX_INITIALIZED_TO_DEFAULT)
  set(CMAKE_INSTALL_PREFIX
      "${PG_HOME}"
      CACHE PATH "default install prefix" FORCE)
endif()

set_target_properties(
  timestamp9
  PROPERTIES OUTPUT_NAME ${TIMESTAMP9_BINARY_NAME}
             PREFIX ""
             C_STANDARD 99
             LINKER_LANGUAGE "C")

# packing part, move to a separate file if this part is too large
include(${CMAKE_CURRENT_SOURCE_DIR}/cmake/Distro.cmake)

if(DEFINED TIMESTAMP9_LAST_RELEASE_PATH)
  message(STATUS "Copy pervious installer from ${TIMESTAMP9_LAST_RELEASE_PATH}")
  file(ARCHIVE_EXTRACT INPUT ${TIMESTAMP9_LAST_RELEASE_PATH} PATTERNS "*.so")
  file(GLOB TIMESTAMP9_PREVIOUS_LIBRARY
       "${CMAKE_BINARY_DIR}/lib/postgresql/*.so")
  install(PROGRAMS ${TIMESTAMP9_PREVIOUS_LIBRARY} DESTINATION "lib/postgresql/")

  get_filename_component(
    TIMESTAMP9_LAST_RELEASE_FILENAME ${TIMESTAMP9_LAST_RELEASE_PATH} NAME CACHE
    "last release installer name")
  string(
    REGEX
    REPLACE "^timestamp9-([0-9]+).[0-9]+.[0-9]+-.*$" "\\1"
            TIMESTAMP9_LAST_MAJOR_VERSION ${TIMESTAMP9_LAST_RELEASE_FILENAME})
  string(
    REGEX
    REPLACE "^timestamp9-[0-9]+.([0-9]+).[0-9]+-.*$" "\\1"
            TIMESTAMP9_LAST_MINOR_VERSION ${TIMESTAMP9_LAST_RELEASE_FILENAME})
  string(
    REGEX
    REPLACE "^timestamp9-[0-9]+.[0-9]+.([0-9]+)-.*$" "\\1"
            TIMESTAMP9_LAST_PATCH_VERSION ${TIMESTAMP9_LAST_RELEASE_FILENAME})

  set(TIMESTAMP9_LAST_VERSION
      "${TIMESTAMP9_LAST_MAJOR_VERSION}.${TIMESTAMP9_LAST_MINOR_VERSION}.${TIMESTAMP9_LAST_PATCH_VERSION}"
  )
endif()

set(tgz_NAME
  "timestamp9-${TIMESTAMP9_MAJOR_VERSION}.${TIMESTAMP9_MINOR_VERSION}.${TIMESTAMP9_PATCH_VERSION}-${TIMESTAMP9_BUILD_NUM}-${DISTRO_NAME}_x86_64"
)
set(CPACK_GENERATOR "TGZ")
set(CPACK_INCLUDE_TOPLEVEL_DIRECTORY OFF)
set(CPACK_PACKAGE_FILE_NAME ${tgz_NAME})
include(CPack)
# create_artifact target is used to tar the package with version into a version-less tarball to be
# used on concourse gcs resource. It will be uploaded to a gcs version file (no timestamp9 version
# string in the file name), and be retrieved in the release step. Then we don't have to firgure out
# a way to add the version string back to the release file name, just untar it.
set(artifact_NAME "timestamp9.tar.gz")
add_custom_target(create_artifact
  COMMAND
  ${CMAKE_COMMAND} --build . --target package
  COMMAND
  ${CMAKE_COMMAND} -E tar zcvf ${artifact_NAME} "${tgz_NAME}.tar.gz")
# packing end

# Create build-info
# The timestamp9-build-info shouldn't be copied to GPDB release by install_gpdb_component
include(${CMAKE_CURRENT_SOURCE_DIR}/cmake/BuildInfo.cmake)
set(build_info_PATH ${CMAKE_CURRENT_BINARY_DIR}/timestamp9-build-info)
BuildInfo_Create(${build_info_PATH}
  VARS
  TIMESTAMP9_GIT_HASH
  TIMESTAMP9_VERSION
  GP_MAJOR_VERSION
  GP_VERSION
  CMAKE_BUILD_TYPE)
# Create build-info end

# Add installcheck targets
add_subdirectory(tests)
if(ENABLE_UPGRADE_TESTS)
  add_subdirectory(upgrade_tests)
endif()

# NOTE: keep install part at the end of file, to overwrite previous binary
install(PROGRAMS "cmake/install_gpdb_component" DESTINATION ".")
install(FILES ${CONTROL_FILE} DESTINATION "share/postgresql/extension/")
install(FILES ${build_info_PATH} DESTINATION ".")
