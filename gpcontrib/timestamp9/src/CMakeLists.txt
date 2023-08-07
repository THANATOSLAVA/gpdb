set(HEADERS
  timestamp9.h)

set(SOURCES
  timestamp9.c
  timestamp9_gp.c)

add_library(${PROJECT_NAME} MODULE ${SOURCES} ${HEADERS})

set(VERSIONED_SQL_FILE
    ${PROJECT_NAME}--${TIMESTAMP9_MAJOR_VERSION}.${TIMESTAMP9_MINOR_VERSION}.${TIMESTAMP9_PATCH_VERSION}.sql)
add_custom_command(
  OUTPUT  ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE}
  COMMAND
    cat ${CMAKE_CURRENT_SOURCE_DIR}/${PROJECT_NAME}.sql ${CMAKE_CURRENT_SOURCE_DIR}/${PROJECT_NAME}_gp.sql > ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE}
  DEPENDS ${PROJECT_NAME}.sql
)
add_custom_target(sqlfiles ALL DEPENDS ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE})

## Parsing upgrade versions from sql files.
file(GLOB ts9sqls "timestamp9*--*.sql")
foreach(ts9sql ${ts9sqls})
  string(REGEX MATCH "--(.*)\.sql" matched_version ${ts9sql})
  list(APPEND UPGRADE_SQL_FILE_VERSIONS ${CMAKE_MATCH_1})
endforeach()
list(REMOVE_DUPLICATES UPGRADE_SQL_FILE_VERSIONS)
list(SORT UPGRADE_SQL_FILE_VERSIONS)

foreach(UPGRADE_SQL_FILE_VERSION ${UPGRADE_SQL_FILE_VERSIONS})
  add_custom_command(
    OUTPUT  ${CMAKE_CURRENT_BINARY_DIR}/timestamp9--${UPGRADE_SQL_FILE_VERSION}.sql
    COMMAND
      cat ${CMAKE_CURRENT_SOURCE_DIR}/timestamp9*--${UPGRADE_SQL_FILE_VERSION}.sql > ${CMAKE_CURRENT_BINARY_DIR}/timestamp9--${UPGRADE_SQL_FILE_VERSION}.sql
  )
  list(APPEND timestamp9_upgrade_DDL ${CMAKE_CURRENT_BINARY_DIR}/timestamp9--${UPGRADE_SQL_FILE_VERSION}.sql)
endforeach()
add_custom_target(upgrade_sqlfiles ALL DEPENDS ${timestamp9_upgrade_DDL})

install(FILES ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE} DESTINATION "share/postgresql/extension/")
install(FILES ${timestamp9_upgrade_DDL} DESTINATION "share/postgresql/extension/")
install(TARGETS ${PROJECT_NAME} DESTINATION "lib/postgresql/")
