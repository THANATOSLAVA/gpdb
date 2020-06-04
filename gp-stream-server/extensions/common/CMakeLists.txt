add_library(gpss.so SHARED gpfmt_version.c)
set_target_properties(gpss.so PROPERTIES
    OUTPUT_NAME "gpss"
    PREFIX ""
    C_STANDARD 99)

# Install
install (
  TARGETS gpss.so
  DESTINATION ${PG_PKG_LIB_DIR}
)
