# Build avro data generator
add_executable(avro_dataconv
    EXCLUDE_FROM_ALL
    avro_dataconv.c)
add_dependencies(avro_dataconv avro)
target_include_directories(avro_dataconv PRIVATE ${dep_INCLUDE_DIR})
target_link_libraries(avro_dataconv PRIVATE "-L${dep_LIB_DIR} -lavro -lz -llzma -lsnappy -lstdc++ -ljansson")
set_target_properties(avro_dataconv
  PROPERTIES
  C_STANDARD 99)

add_executable(avro_datagen
    EXCLUDE_FROM_ALL
    avro_datagen.c)
add_dependencies(avro_datagen avro)
target_include_directories(avro_datagen PRIVATE ${dep_INCLUDE_DIR})
# Static link as much as possible. Mainly to solve the confusion between
# /lib64/libstdc++.so and /opt/gcc/lib/libstdc++.so. That happens when calling
# avro_datagen in go test avro_format_tester.
target_link_libraries(avro_datagen PRIVATE "-L${dep_LIB_DIR} -Wl,-Bstatic -lavro -lsnappy -lstdc++ -ljansson -Wl,-Bdynamic -lz -llzma")
# TODO: This doesn't look good. the binary should always be put into the output dir.
#       Compromise with the old data generator behaviour for now.
set_target_properties(avro_datagen
  PROPERTIES
  RUNTIME_OUTPUT_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
  C_STANDARD 99)

# Generate avro test data
add_custom_target(gen_test_data_avro
    COMMAND ${CMAKE_COMMAND} -E env PATH=${CMAKE_CURRENT_SOURCE_DIR}:$ENV{PATH} ./generate_data.sh
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMENT "Generating avro test data")
add_dependencies(gen_test_data_avro avro_datagen)
add_dependencies(gen_test_data gen_test_data_avro)

# Regress tests
list(APPEND avro_regress_TARGETS
    avro_setup
    avro_two_records
    avro_two_records_deflate
    avro_two_records_lzma
    avro_two_records_snappy
    avro_two_batches
    avro_invalid_magic
    avro_invalid_data
    avro_error_limit
    avro_error_limit_data
    avro_bad_rows
    avro_bytes_field
    avro_huge_data
    avro_early_eof
    # standalone schema
    avro_two_records_ss
    avro_two_batches_ss
    avro_invalid_magic_ss
    avro_early_eof_ss
    avro_invalid_data_ss
    avro_error_limit_ss
    avro_error_limit_data_ss
    avro_huge_data_ss
    avro_bad_rows_ss
    avro_invalid_schema_ss)

RegressTarget_Add(installcheck_avro_fmt
    REGRESS ${avro_regress_TARGETS}
    INIT_FILE init_file
    DATA_DIR data
    INPUT_DIR input
    OUTPUT_DIR output${GP_MAJOR_VERSION})
add_dependencies(installcheck installcheck_avro_fmt)
