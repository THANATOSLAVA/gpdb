# Build gpfmt_gpss.so
list(APPEND gpfmt_gpss_SRC
    gpfmt_gpss.c
    gpfmt_delimiter_impl.c
    gpfmt_text_impl.c
    gpfmt_json_impl.c
    gpfmt_avro_common.c
    gpfmt_avro_impl.c
    gpfmt_binary_impl.c
    gpfmt_confluent_avro_impl.c
    gpfmt_multi_container.c
    base64.c
    avro_file_container.c
    avro_standalone_schema.c
    kv_json.c
    kv_delimited.c
    kv_binary.c
    kv_custom.c)
if (NOT ${GP_MAJOR_VERSION} EQUAL 5)
list(APPEND gpfmt_gpss_SRC
    types/gp_json.c
    types/gp_jsonb.c)
elseif (${GP_MAJOR_VERSION} EQUAL 5)
list(APPEND gpfmt_gpss_SRC
    types/gp_json.c)
else()
message("gptype_gpss is not supported on gpdb${GP_MAJOR_VERSION} yet.")
endif()

add_library(gpfmt_gpss MODULE ${gpfmt_gpss_SRC})

set_target_properties(gpfmt_gpss
    PROPERTIES
    OUTPUT_NAME "gpfmt_gpss"
    PREFIX ""
    C_STANDARD 99
    LINKER_LANGUAGE "CXX"
    INSTALL_RPATH "$ORIGIN"
    )
if (dep_AUTO_BUILD)
    add_dependencies(gpfmt_gpss libserdes)
endif()
target_include_directories(gpfmt_gpss PRIVATE ${dep_INCLUDE_DIR})
target_link_libraries(gpfmt_gpss PRIVATE ${dep_LIB_DIR}/libavro.a)
target_link_libraries(gpfmt_gpss PRIVATE ${dep_LIB_DIR}/libserdes.a)
target_link_libraries(gpfmt_gpss PRIVATE ${dep_LIB_DIR}/libjansson.a)
target_link_libraries(gpfmt_gpss PRIVATE ${dep_LIB_DIR}/libsnappy.a)
target_link_libraries(gpfmt_gpss PRIVATE libgmp.so)
if (APPLE)
    # FIXME: MAC doesn't support either '--version-script' nor '--exclude-libs'.
    #        So there is no easy way to solve the conflicts symbols problem on
    #        MAC. We just live with the problem on MAC for now until it has to
    #        be fixed.
    # C++ linker has to be used on MAC to link with snappy.
    set_target_properties(gpfmt_gpss PROPERTIES LINKER_LANGUAGE CXX)
    # HACK for MAC. These two dependencies are not handled well automatically.
    target_link_options(gpfmt_gpss PRIVATE -lz -lcurl)
    target_link_options(gpfmt_gpss PRIVATE -bundle_loader ${PG_BIN_DIR}/postgres)
else()
    target_link_options(gpfmt_gpss PRIVATE
        "-Wl,--version-script=${CMAKE_CURRENT_SOURCE_DIR}/../gpss.ld.version")
endif()
target_link_libraries(gpfmt_gpss PRIVATE lzma)

# Install
install (
  TARGETS gpfmt_gpss
  DESTINATION ${PG_PKG_LIB_DIR}
)

# Add testing data generation
add_subdirectory(regress/avro_fmt)
add_subdirectory(regress/delimiter_fmt)
add_subdirectory(regress/text_fmt)
