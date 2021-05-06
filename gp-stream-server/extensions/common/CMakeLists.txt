list(APPEND gpss_SRC
    gpfmt_version.c
)

if (${GP_MAJOR_VERSION} EQUAL 6)
list(APPEND gpss_SRC
    dataflow_guc.c)
else()
message("dataflow.prefer_custom_text is not supported on gpdb${GP_MAJOR_VERSION}.")
endif()

add_library(gpss.so SHARED ${gpss_SRC})
set_target_properties(gpss.so PROPERTIES
    OUTPUT_NAME "gpss"
    PREFIX ""
    C_STANDARD 99)

# Install
install (
  TARGETS gpss.so
  DESTINATION ${PG_PKG_LIB_DIR}
)
