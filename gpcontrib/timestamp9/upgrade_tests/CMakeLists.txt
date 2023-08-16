file(READ "upgrade_schedule" UPGRADE_SCHEDULE_CONTENTS)

STRING(REGEX REPLACE ";" "\\\\;" UPGRADE_SCHEDULE_CONTENTS "${UPGRADE_SCHEDULE_CONTENTS}")
STRING(REGEX REPLACE "\n" ";" UPGRADE_SCHEDULE_CONTENTS "${UPGRADE_SCHEDULE_CONTENTS}")

add_custom_target(upgradecheck)


## Prepare the extension of the "current" version (the version number is specified in the VERSION file).
set(TARGET_VERSION "current")
if(NOT DEFINED VERSIONED_TARBALL_current)
  add_custom_target(prepare_current_version_tarball
    DEPENDS create_artifact
    COMMAND
      mkdir -p ${CMAKE_CURRENT_BINARY_DIR}/data/tarball_current/
    COMMAND
      cp ${CMAKE_CURRENT_BINARY_DIR}/../${tgz_NAME}.tar.gz ${CMAKE_CURRENT_BINARY_DIR}/data/tarball_current/
    )
endif()

foreach(UPGRADE_SCHEDULE ${UPGRADE_SCHEDULE_CONTENTS})
  string(FIND "${UPGRADE_SCHEDULE}" "#" IS_COMMENT_LINE)
  if("${IS_COMMENT_LINE}" EQUAL 0)
    continue()
  endif()

  set(BASE_VERSION ${UPGRADE_SCHEDULE})

  ## Check if packages of base version are provided.
  if(NOT DEFINED VERSIONED_TARBALL_${BASE_VERSION})
    message(FATAL_ERROR "Variable VERSIONED_TARBALL_${BASE_VERSION} is not defined for upgrading test schedule ${UPGRADE_SCHEDULE}.\n"
                        "The variable should be provided by appending the following argument to cmake command:\n"
			"-DVERSIONED_TARBALL_${BASE_VERSION}=/<path>/<to>/<tarball>")
  endif()

  ## Prepare released tarballs.
  file(COPY ${VERSIONED_TARBALL_${BASE_VERSION}}
    DESTINATION ${CMAKE_CURRENT_BINARY_DIR}/data/tarball_${BASE_VERSION}/)
  if(DEFINED VERSIONED_TARBALL_current)
    file(COPY ${VERSIONED_TARBALL_current}
      DESTINATION ${CMAKE_CURRENT_BINARY_DIR}/data/tarball_current/)
  endif()

  ## Generate files for upgrading tests.
  file(READ ${CMAKE_CURRENT_SOURCE_DIR}/../tests/regress_schedule REGRESS_SCHEDULE_CONTENT)
  file(READ ${CMAKE_CURRENT_SOURCE_DIR}/regress_schedule UPGRADE_REGRESS_SCHEDULE_CONTENT)
  file(WRITE ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/regress_schedule
       ${UPGRADE_REGRESS_SCHEDULE_CONTENT}
       ${REGRESS_SCHEDULE_CONTENT})
  file(GLOB regress_sql_files ${CMAKE_CURRENT_SOURCE_DIR}/../tests/sql/*.sql)
  file(COPY ${regress_sql_files}
       DESTINATION ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/sql/)
  file(GLOB regress_expected_files ${CMAKE_CURRENT_SOURCE_DIR}/../tests/expected/*.out)
  file(COPY ${regress_expected_files}
       DESTINATION ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/expected/)
  configure_file(sql/install-old-version-extension.sql.in
                 ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/sql/install-old-version-extension.sql)
  configure_file(expected/install-old-version-extension.out.in
                 ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/expected/install-old-version-extension.out)
  configure_file(sql/upgrade-to-current-version-extension.sql.in
                 ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/sql/upgrade-to-current-version-extension.sql)
  configure_file(expected/upgrade-to-current-version-extension.out.in
                 ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/expected/upgrade-to-current-version-extension.out)

  ## Generate testing targets.
  if(NOT DEFINED VERSIONED_TARBALL_current)
    RegressTarget_Add(test_upgrading_from_${BASE_VERSION}_to_current
      INIT_FILE ${CMAKE_CURRENT_SOURCE_DIR}/init_file
      RESULTS_DIR ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/results
      SQL_DIR ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/sql
      EXPECTED_DIR ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/expected
      DATA_DIR ${CMAKE_CURRENT_BINARY_DIR}/data
      SCHEDULE_FILE ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/regress_schedule
      REGRESS_OPTS --dbname=contrib_upragding_from_${BASE_VERSION}_to_current
      DEPENDS prepare_current_version_tarball)
  else()
    RegressTarget_Add(test_upgrading_from_${BASE_VERSION}_to_current
      INIT_FILE ${CMAKE_CURRENT_SOURCE_DIR}/init_file
      RESULTS_DIR ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/results
      SQL_DIR ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/sql
      EXPECTED_DIR ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/expected
      DATA_DIR ${CMAKE_CURRENT_BINARY_DIR}/data
      SCHEDULE_FILE ${CMAKE_CURRENT_BINARY_DIR}/${BASE_VERSION}--current/regress_schedule
      REGRESS_OPTS --dbname=contrib_upragding_from_${BASE_VERSION}_to_current
      )
  endif()
  add_dependencies(upgradecheck test_upgrading_from_${BASE_VERSION}_to_current)
endforeach()
