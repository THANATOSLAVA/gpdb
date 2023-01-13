set(HEADERS
  timestamp9.h)

set(SOURCES
  timestamp9.c)

list(APPEND timestamp9_upgrade_DDL
            timestamp9--1.1.0--1.2.0.sql)

add_library(${PROJECT_NAME} MODULE ${SOURCES} ${HEADERS})

set(VERSIONED_SQL_FILE
    ${PROJECT_NAME}--${TIMESTAMP9_MAJOR_VERSION}.${TIMESTAMP9_MINOR_VERSION}.${TIMESTAMP9_PATCH_VERSION}.sql)
add_custom_command(
  OUTPUT  ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE}
  COMMAND cp ${CMAKE_CURRENT_SOURCE_DIR}/${PROJECT_NAME}.sql ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE}
  DEPENDS ${PROJECT_NAME}.sql
)
add_custom_target(sqlfiles ALL DEPENDS ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE})

install(FILES ${CMAKE_CURRENT_BINARY_DIR}/${VERSIONED_SQL_FILE} DESTINATION "share/postgresql/extension/")
install(FILES ${timestamp9_upgrade_DDL} DESTINATION "share/postgresql/extension/")
install(TARGETS ${PROJECT_NAME} DESTINATION "lib/postgresql/")
