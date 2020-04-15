add_library(gpss SHARED gpfmt_version.c)
set_target_properties(gpss PROPERTIES
    OUTPUT_NAME "gpss"
    PREFIX ""
    C_STANDARD 99)

# Install
install (
  TARGETS gpss
  DESTINATION ${PG_PKG_LIB_DIR}
)
