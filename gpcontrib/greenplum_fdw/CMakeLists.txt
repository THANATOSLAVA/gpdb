# Build greenplum_fdw.so
list(APPEND greenplum_fdw_SRC
    connection.c
    deparse.c
    greenplum_fdw.c
    option.c)

add_library(greenplum_fdw MODULE ${greenplum_fdw_SRC})

set_target_properties(greenplum_fdw
    PROPERTIES
    OUTPUT_NAME "greenplum_fdw"
    PREFIX ""
    C_STANDARD 99
    LINKER_LANGUAGE "C"
    )

# avoid to link with backend libpq, and static link wich frontend libpq
# target_link_options(-Wl,--exclude-libs=libpq.a) will prevent the compiler to link with backend libpq
# target_link_libraries(${PG_LIB_DIR}/libpq.a) will tell the compiler link with frontend libpq,
# and the file name ends with .a, cmake will use static link
target_link_options(greenplum_fdw BEFORE
    PRIVATE
    -Wl,--exclude-libs=libpq.a
)
target_link_libraries(greenplum_fdw PRIVATE ${PG_LIB_DIR}/libpq.a)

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
