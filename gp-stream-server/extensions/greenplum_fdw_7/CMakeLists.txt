# Build greenplum_fdw.so
list(APPEND greenplum_fdw_SRC
    connection.c
    deparse.c
    greenplum_fdw.c
    shippable.c
    option.c)

add_library(greenplum_fdw MODULE ${greenplum_fdw_SRC})

set_target_properties(greenplum_fdw
    PROPERTIES
    OUTPUT_NAME "greenplum_fdw"
    PREFIX ""
    C_STANDARD 99
    LINKER_LANGUAGE "C"
    )
target_link_libraries(greenplum_fdw ${PG_LIB_DIR}/libpq.so)
target_include_directories(greenplum_fdw PRIVATE ${PG_INCLUDE_DIR})
target_include_directories(greenplum_fdw PRIVATE ${dep_INCLUDE_DIR})

# Install
install (
  TARGETS greenplum_fdw
  DESTINATION ${PG_PKG_LIB_DIR}
)
install (
    FILES
    greenplum_fdw.control
    DESTINATION "${PG_SHARE_DIR}/extension"
)
file(GLOB GREENPLUM_FDW_SQLS "${CMAKE_CURRENT_SOURCE_DIR}/*.sql")
install (
    FILES
    ${GREENPLUM_FDW_SQLS}
    DESTINATION "${PG_SHARE_DIR}/extension")
