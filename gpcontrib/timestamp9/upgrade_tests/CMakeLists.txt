file(READ "upgrade_schedule" UPGRADE_SCHEDULE_CONTENTS)

STRING(REGEX REPLACE ";" "\\\\;" UPGRADE_SCHEDULE_CONTENTS "${UPGRADE_SCHEDULE_CONTENTS}")
STRING(REGEX REPLACE "\n" ";" UPGRADE_SCHEDULE_CONTENTS "${UPGRADE_SCHEDULE_CONTENTS}")

add_custom_target(upgradecheck)
foreach(UPGRADE_SCHEDULE ${UPGRADE_SCHEDULE_CONTENTS})
  string(FIND "${UPGRADE_SCHEDULE}" "#" IS_COMMENT_LINE)
  string(FIND "${UPGRADE_SCHEDULE}" "--" IS_SCHEDULE)
  if(("${IS_COMMENT_LINE}" EQUAL 0) OR ("${IS_SCHEDULE}" EQUAL -1))
    continue()
  endif()

  ## Split "<BASE_VERSION>--<TARGET_VERSION>" pair to BASE_VERSION and TARGET_VERSION.
  string(REPLACE "--" ";" VERSIONS_LIST ${UPGRADE_SCHEDULE})
  list(GET VERSIONS_LIST 0 BASE_VERSION)
  list(GET VERSIONS_LIST 1 TARGET_VERSION)

  ## Check if packages of base version and target version are provided.
  if(NOT DEFINED VERSIONED_TARBALL_${BASE_VERSION})
    message(FATAL_ERROR "Variable VERSIONED_TARBALL_${BASE_VERSION} is not defined for upgrading test schedule ${UPGRADE_SCHEDULE}.\n"
                        "The variable should be provided by appending the following argument to cmake command:\n"
			"-DVERSIONED_TARBALL_${BASE_VERSION}=/<path>/<to>/<tarball>")
  endif()
  if(NOT DEFINED VERSIONED_TARBALL_${TARGET_VERSION})
    message(FATAL_ERROR "Variable VERSIONED_TARBALL_${TARGET_VERSION} is not defined for upgrading test schedule ${UPGRADE_SCHEDULE}.\n"
                        "The variable should be provided by appending the following argument to cmake command:\n"
			"-DVERSIONED_TARBALL_${TARGET_VERSION}=/<path>/<to>/<tarball>")
  endif()

  if(TARGET_VERSION STREQUAL "current")
    ## Sometimes, we use "current" to refer the latest version, try to convert the
    ## "current" version to its actual version.
    set(ACTUAL_TARGET_VERSION ${TIMESTAMP9_MAJOR_VERSION}.${TIMESTAMP9_MINOR_VERSION}.${TIMESTAMP9_PATCH_VERSION})
  else()
    string(REGEX REPLACE "^([0-9]+).[0-9]+.[0-9]+-.*$" "\\1" TARGET_MAJOR_VERSION ${TARGET_VERSION})
    string(REGEX REPLACE "^[0-9]+.([0-9]+).[0-9]+-.*$" "\\1" TARGET_MINOR_VERSION ${TARGET_VERSION})
    string(REGEX REPLACE "^[0-9]+.[0-9]+.([0-9]+)-.*$" "\\1" TARGET_PATCH_VERSION ${TARGET_VERSION})
    set(ACTUAL_TARGET_VERSION ${TARGET_MAJOR_VERSION}.${TARGET_MINOR_VERSION}.${TARGET_PATCH_VERSION})
  endif()

  ## Prepare released tarballs.
  file(COPY ${VERSIONED_TARBALL_${BASE_VERSION}}
    DESTINATION ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--${ACTUAL_TARGET_VERSION}/data/tarball_${BASE_VERSION})
  file(COPY ${VERSIONED_TARBALL_${TARGET_VERSION}}
    DESTINATION ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--${ACTUAL_TARGET_VERSION}/data/tarball_${ACTUAL_TARGET_VERSION})

  ## Generate testing target.
  RegressTarget_Add(test_upgrading_from_${BASE_VERSION}_to_${ACTUAL_TARGET_VERSION}
    INIT_FILE ${CMAKE_CURRENT_SOURCE_DIR}/init_file
    RESULTS_DIR ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--${ACTUAL_TARGET_VERSION}/results
    SOURCE_INPUT_DIR ${CMAKE_CURRENT_SOURCE_DIR}/${BASE_VERSION}--${ACTUAL_TARGET_VERSION}/input
    SOURCE_OUTPUT_DIR ${CMAKE_CURRENT_SOURCE_DIR}/${BASE_VERSION}--${ACTUAL_TARGET_VERSION}/output
    DATA_DIR ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--${ACTUAL_TARGET_VERSION}/data
    SCHEDULE_FILE ${CMAKE_CURRENT_SOURCE_DIR}/${BASE_VERSION}--${ACTUAL_TARGET_VERSION}/regress_schedule
    REGRESS_OPTS --dbname=contrib_upragding)
  add_dependencies(upgradecheck test_upgrading_from_${BASE_VERSION}_to_${ACTUAL_TARGET_VERSION})
endforeach()
