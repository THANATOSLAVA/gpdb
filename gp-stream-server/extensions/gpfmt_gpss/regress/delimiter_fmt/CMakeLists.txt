# Generate test data
# TODO: Only generate huge data now. Maybe other data should be generated
#       as well?
add_custom_target(delimiter_datagen
    COMMAND LD_LIBRARY_PATH= go build -o delimiter_datagen generator/single_line/write_huge_data/write_huge_data.go
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR})
add_custom_target(gen_test_data_delimiter
    COMMAND ./delimiter_datagen
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMENT "Generating delimiter test data"
    DEPENDS delimiter_datagen)
add_dependencies(gen_test_data gen_test_data_delimiter)

add_custom_target(delimiter_datagen_multi_line_with_quote_huge_data
    COMMAND LD_LIBRARY_PATH= go build -o delimiter_datagen_multi_line_with_quote_huge_data generator/multi_line_with_quote/with_quote_huge_data/multi_line_with_quote_huge_data.go
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR})
add_custom_target(gen_test_data_delimiter_multi_line_with_quote_huge_data
    COMMAND ./delimiter_datagen_multi_line_with_quote_huge_data
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMENT "Generating delimiter multi line with quote test data"
    DEPENDS delimiter_datagen_multi_line_with_quote_huge_data)
add_dependencies(gen_test_data gen_test_data_delimiter_multi_line_with_quote_huge_data)

add_custom_target(delimiter_datagen_multi_line_without_quote_huge_data
    COMMAND LD_LIBRARY_PATH= go build -o delimiter_datagen_multi_line_without_quote_huge_data generator/multi_line_without_quote/without_quote_huge_data/multi_line_without_quote_huge_data.go
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR})
add_custom_target(gen_test_data_delimiter_multi_line_without_quote_huge_data
    COMMAND ./delimiter_datagen_multi_line_without_quote_huge_data
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMENT "Generating delimiter multi line without quote test data"
    DEPENDS delimiter_datagen_multi_line_without_quote_huge_data)
add_dependencies(gen_test_data gen_test_data_delimiter_multi_line_without_quote_huge_data)