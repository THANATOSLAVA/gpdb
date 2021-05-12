# Generate test data
# TODO: Only generate huge data now. Maybe other data should be generated
#       as well?
add_custom_target(delimiter_datagen
    COMMAND LD_LIBRARY_PATH= go build -o delimiter_datagen generator/write_huge_data/write_huge_data.go
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR})
add_custom_target(gen_test_data_delimiter
    COMMAND ./delimiter_datagen
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMENT "Generating delimiter test data"
    DEPENDS delimiter_datagen)
add_dependencies(gen_test_data gen_test_data_delimiter)
