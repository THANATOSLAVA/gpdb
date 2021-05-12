add_custom_target(text_datagen
    COMMAND LD_LIBRARY_PATH= go build -o text_datagen generator/large_row_data/large_row_data.go
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR})
add_custom_target(gen_test_data_text
    COMMAND ./text_datagen
    WORKING_DIRECTORY ${CMAKE_CURRENT_SOURCE_DIR}
    COMMENT "Generating text test data"
    DEPENDS text_datagen)
add_dependencies(gen_test_data gen_test_data_text)
