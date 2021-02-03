# CMake module for create ginkgo test target.
# This creates a target with the given name. Then a series of sub ginkgo
# targets are created based on the test directorios.
# make <name> will run all the ginko test targets declared in the TEST_DIRS
# The individual sub ginkgo target can also be executed by:
# make <name>_<test_dir1>
# Please notice the '/' in TEST_DIRS will be replaced by '_' as the sub
# target name.
#
# Usage:
# RegressTarget_Add(<name>
#   [COVERAGE_DIR <dir_of_coverage_files>]
#   [COVERAGE_FILE <path_to_coverage_file>]
#   [COVER_MODE <mode_of_coverage>]
#   [SUB_TARGET_NAME <the_preferred_name_of_the_sub_ginkgo_target>]
#   [ENV_ARGS <arg1=xxx> <arg2=xxx> ...]
#   ARGS <ginkgo_arg1> <ginkgo_arg2> ...
#   TEST_DIRS <go_test_directories>
# )
# All the file path can be the relative path to ${CMAKE_CURRENT_SOURCE_DIR}.
#
# Example:
#GinkgoTarget_Add(unittest
#    ARGS -v -gcflags -l -cover -coverprofile=c.out -race
#    TEST_DIRS
#    cmd
#    cmd/e2e/testutil)

include_guard()
function(GinkgoTarget_Add name)
    cmake_parse_arguments(
        arg
        ""
        "COVERAGE_DIR;COVERAGE_FILE;COVER_MODE;SUB_TARGET_NAME"
        "ENV_ARGS;ARGS;TEST_DIRS"
        ${ARGN})

    # Set up extra args
    set(ginkgo_args)
    foreach(r IN LISTS arg_ARGS)
        set(ginkgo_args ${ginkgo_args} ${r})
    endforeach()
    # Create target ${name} as the top test target
    if (NOT TARGET ${name})
        add_custom_target(${name})
    endif()
    # Check if the coverage should be enabled
    set(create_cov_dir_cmd ${CMAKE_COMMAND} -E echo "Coverage is not enabled")
    if (arg_COVERAGE_DIR AND arg_COVERAGE_FILE)
        message(FATAL_ERROR "Only one of 'COVERAGE_FILE' or 'COVERAGE_DIR' can be specified.")
    endif()
    if (arg_COVERAGE_DIR OR arg_COVERAGE_FILE)
        if(arg_COVER_MODE)
            set(ginkgo_args ${ginkgo_args} -covermode=${arg_COVER_MODE})
        endif()
    endif()
    # Generate ginkgo command for every subdir
    foreach(r IN LISTS arg_TEST_DIRS)
        set(test_dir ${CMAKE_CURRENT_SOURCE_DIR}/${r})
        if (arg_COVERAGE_FILE)
            get_filename_component(cov_dir ${arg_COVERAGE_FILE} DIRECTORY)
            set(create_cov_dir_cmd ${CMAKE_COMMAND} -E make_directory ${cov_dir})
            set(ginkgo_args ${ginkgo_args} -cover -coverprofile=${arg_COVERAGE_FILE})
        endif()
        if (arg_COVERAGE_DIR)
            set(cov_dir "${arg_COVERAGE_DIR}/${r}")
            set(create_cov_dir_cmd ${CMAKE_COMMAND} -E make_directory ${cov_dir})
            set(cov_path "${cov_dir}/coverage.out")
            set(ginkgo_args ${ginkgo_args} -cover -coverprofile=${cov_path})
        endif()
        string(REPLACE "/" "_" r ${r})
        set(sub_target ${name}_${r})
        if(arg_SUB_TARGET_NAME)
            set(sub_target ${arg_SUB_TARGET_NAME})
        endif()
        add_custom_target(
            ${sub_target}
            WORKING_DIRECTORY ${test_dir}
            COMMAND ${CMAKE_COMMAND} -E echo "Start running ginkgo in ${test_dir} with ENVs:"
            COMMAND ${CMAKE_COMMAND} -E echo ${arg_ENV_ARGS}
            COMMAND ${create_cov_dir_cmd}
            COMMAND ${arg_ENV_ARGS} ginkgo ${ginkgo_args})
        add_dependencies(${name} ${sub_target})
    endforeach()
endfunction()

