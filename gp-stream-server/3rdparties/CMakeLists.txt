# CMake file for build gpss dependencies libraries
#
# Variables:
# GPSS_DEP_BASE_DIR - the install prefix of the dependencies.
#
# Targets:
# 'all' target only includes libraries which are needed by
# extention build.

cmake_minimum_required(VERSION 3.12)
# https://cmake.org/cmake/help/latest/policy/CMP0097.html#policy:CMP0097
cmake_policy(SET CMP0097 NEW)
project(gpss_dep)

if(NOT GPSS_DEP_BASE_DIR)
    set(GPSS_DEP_BASE_DIR ${CMAKE_CURRENT_BINARY_DIR}/3rdparties)
endif()

include(${CMAKE_ROOT}/Modules/ExternalProject.cmake)

if(USE_GPDB_SSL AND DEFINED PG_LIB_DIR)
    if(EXISTS ${PG_LIB_DIR}/libssl.so AND EXISTS ${PG_LIB_DIR}/libcrypto.so)
        message(STATUS "Build librdkafka with 'libssl.so' and 'libcrypto.so' under ${PG_LIB_DIR}/lib.")
        set(librdkafka_LIB_PATH ${PG_LIB_DIR})
    endif()
endif()

# Build jansson
ExternalProject_Add(jansson
    GIT_REPOSITORY https://github.com/akheron/jansson.git
    GIT_TAG v2.11
    GIT_SHALLOW ON
    SOURCE_DIR ${PROJECT_SOURCE_DIR}/../3rdparties/jansson
    INSTALL_DIR ${GPSS_DEP_BASE_DIR}
    CMAKE_ARGS
    -DCMAKE_C_COMPILER=${CMAKE_C_COMPILER}
    -DCMAKE_CXX_COMPILER=${CMAKE_CXX_COMPILER}
    -DCMAKE_INSTALL_PREFIX:PATH=<INSTALL_DIR>
    -DJANSSON_BUILD_DOCS=OFF
    -DJANSSON_WITHOUT_TESTS=ON
)

# Build snappy
# -DCMAKE_INSTALL_LIBDIR=lib to avoid it install snappy.a to lib64
ExternalProject_Add(snappy
    GIT_REPOSITORY https://github.com/google/snappy.git
    GIT_TAG 1.1.7
    GIT_SHALLOW ON
    SOURCE_DIR ${PROJECT_SOURCE_DIR}/../3rdparties/snappy
    INSTALL_DIR ${GPSS_DEP_BASE_DIR}
    CMAKE_ARGS
    -DCMAKE_C_COMPILER=${CMAKE_C_COMPILER}
    -DCMAKE_CXX_COMPILER=${CMAKE_CXX_COMPILER}
    -DCMAKE_INSTALL_LIBDIR=lib
    -DCMAKE_INSTALL_PREFIX:PATH=<INSTALL_DIR>
    -DSNAPPY_BUILD_TESTS=OFF
    -DCMAKE_POSITION_INDEPENDENT_CODE=ON
    INSTALL_COMMAND
    make install &&
    install -D ${PROJECT_SOURCE_DIR}/../3rdparties/libsnappy.pc.in "<INSTALL_DIR>/lib/pkgconfig/libsnappy.pc" &&
    sed -i.bak  "s|@PREFIX@|<INSTALL_DIR>|g" "<INSTALL_DIR>/lib/pkgconfig/libsnappy.pc" &&
    cmake -E remove -f "<INSTALL_DIR>/lib/pkgconfig/libsnappy.pc.bak"
)

# Build avro
# -DJANSSON_INCLUDE_DIR is needed since pkg_check_modules fails to set it correctly
# us, however, there is no better way to not build it.
# A patch is needed for the avro datafile stream reading. See commens in
# patch.sh
# The avro CMakeLists does support to configure the build for static lib only. So
# we add custom commands for that.
ExternalProject_Add(avro
    GIT_REPOSITORY https://github.com/apache/avro.git
    GIT_TAG 4e03a4c2
    # GIT_SHALLOW ON doesn't work with SHA1
    GIT_SHALLOW OFF
    # don't checkout the submodules
    GIT_SUBMODULES ""
    SOURCE_DIR ${PROJECT_SOURCE_DIR}/../3rdparties/avro
    SOURCE_SUBDIR lang/c
    INSTALL_DIR ${GPSS_DEP_BASE_DIR}
    PATCH_COMMAND
    bash ${CMAKE_CURRENT_SOURCE_DIR}/patch/patch.sh ${CMAKE_CURRENT_SOURCE_DIR}/avro ${CMAKE_CURRENT_SOURCE_DIR}/patch/add_support_for_logical_types_add_JSON_ALLOW_NUL_flag_to_allow_decode__u0000_Add_avro_file.patch
    CMAKE_ARGS
    -DCMAKE_C_COMPILER=${CMAKE_C_COMPILER}
    -DCMAKE_CXX_COMPILER=${CMAKE_CXX_COMPILER}
    -DCMAKE_POSITION_INDEPENDENT_CODE=ON
    -DCMAKE_INSTALL_PREFIX:PATH=<INSTALL_DIR>
    -DPKG_CONFIG_USE_CMAKE_PREFIX_PATH=ON
    -DCMAKE_PREFIX_PATH=${GPSS_DEP_BASE_DIR}
    -DJANSSON_INCLUDE_DIR=${GPSS_DEP_BASE_DIR}/include
    BUILD_COMMAND
    ${CMAKE_COMMAND} --build . --target avro-static -j
    INSTALL_COMMAND
    ${CMAKE_COMMAND} -E copy "<BINARY_DIR>/src/avro-c.pc" "<INSTALL_DIR>/lib/pkgconfig/avro-c.pc" &&
    ${CMAKE_COMMAND} -E copy "<BINARY_DIR>/src/libavro.a" "<INSTALL_DIR>/lib/libavro.a" &&
    ${CMAKE_COMMAND} -E copy "<SOURCE_DIR>/lang/c/src/avro.h" "<INSTALL_DIR>/include" &&
    ${CMAKE_COMMAND} -E copy_directory "<SOURCE_DIR>/lang/c/src/avro" "<INSTALL_DIR>/include/avro/"
)

ExternalProject_Add(kafka-ldap-authenticator
    GIT_REPOSITORY https://github.com/sverrehu/simplest-possible-kafka-sasl-plaintext-ldap-authenticator.git
    GIT_TAG ff086dbd
    GIT_SHALLOW OFF
    SOURCE_DIR ${PROJECT_SOURCE_DIR}/../3rdparties/simplest-possible-kafka-sasl-plaintext-ldap-authenticator
    PATCH_COMMAND
    bash ${CMAKE_CURRENT_SOURCE_DIR}/patch/patch.sh ${CMAKE_CURRENT_SOURCE_DIR}/simplest-possible-kafka-sasl-plaintext-ldap-authenticator ${CMAKE_CURRENT_SOURCE_DIR}/patch/simplest-possible-kafka-sasl-plaintext-ldap-authenticator.patch
    BUILD_IN_SOURCE ON
    CONFIGURE_COMMAND mvn clean
    BUILD_COMMAND mvn compile package -DskipTests
    INSTALL_COMMAND mvn install -DskipTests
)

add_dependencies(avro jansson snappy)

# Build libserdes
# NOTE: the ":" after xxx/lib/pkgconfig is needed because of the stupid build script of libserdes
ExternalProject_Add(libserdes
    GIT_REPOSITORY https://github.com/confluentinc/libserdes.git
    GIT_TAG b259d15f
    GIT_SHALLOW ON
    SOURCE_DIR ${PROJECT_SOURCE_DIR}/../3rdparties/libserdes
    INSTALL_DIR ${GPSS_DEP_BASE_DIR}
    PATCH_COMMAND
    bash ${CMAKE_CURRENT_SOURCE_DIR}/patch/patch.sh ${CMAKE_CURRENT_SOURCE_DIR}/libserdes ${CMAKE_CURRENT_SOURCE_DIR}/patch/libserdes.patch
    BUILD_IN_SOURCE ON
    CONFIGURE_COMMAND
    make distclean &&
    PKG_CONFIG_PATH=${GPSS_DEP_BASE_DIR}/lib/pkgconfig: ./configure --prefix=<INSTALL_DIR>
    BUILD_COMMAND
    make libs
)
add_dependencies(libserdes avro)

# Build protobuf
# Only build the libprotobuf.a. And install it along with header files.
# The other parts of protobuf can still be built manually. Just go to the
# build dir of protobuf, do 'make <target>'.
ExternalProject_Add(protobuf
    GIT_REPOSITORY https://github.com/protocolbuffers/protobuf.git
    GIT_TAG v3.5.1
    GIT_SHALLOW ON
    GIT_SUBMOUDLES ""
    GIT_SUBMODULES_RECURSE OFF
    GIT_PROGRESS ON
    SOURCE_DIR ${PROJECT_SOURCE_DIR}/../3rdparties/protobuf
    INSTALL_DIR ${GPSS_DEP_BASE_DIR}
    SOURCE_SUBDIR cmake
    CMAKE_ARGS
    -DCMAKE_C_COMPILER=${CMAKE_C_COMPILER}
    -DCMAKE_CXX_COMPILER=${CMAKE_CXX_COMPILER}
    -Dprotobuf_BUILD_TESTS=OFF
    -Dprotobuf_BUILD_EXAMPLES=OFF
    -DCMAKE_POSITION_INDEPENDENT_CODE=ON
    -DCMAKE_INSTALL_LIBDIR=lib
    -DCMAKE_INSTALL_PREFIX=<INSTALL_DIR>
    BUILD_COMMAND
    ${CMAKE_COMMAND} --build . --target libprotobuf -j
    INSTALL_COMMAND
    ${CMAKE_COMMAND} -E copy "<BINARY_DIR>/protobuf.pc" "<INSTALL_DIR>/lib/pkgconfig/protobuf.pc" &&
    ${CMAKE_COMMAND} -DCOMPONENT=protobuf-export -P <BINARY_DIR>/cmake_install.cmake &&
    ${CMAKE_COMMAND} -DCOMPONENT=libprotobuf -P <BINARY_DIR>/cmake_install.cmake &&
    ${CMAKE_COMMAND} -DCOMPONENT=protobuf-headers -P <BINARY_DIR>/cmake_install.cmake
)

# Build librdkafka
# -DWITH_ZSTD=OFF disabled zstd
# See https://github.com/pivotal/gp-stream-server/pull/219 for more info
ExternalProject_Add(librdkafka
    GIT_REPOSITORY https://github.com/edenhill/librdkafka.git
    GIT_TAG v1.4.2
    GIT_SHALLOW ON
    SOURCE_DIR ${PROJECT_SOURCE_DIR}/../3rdparties/librdkafka
    INSTALL_DIR ${GPSS_DEP_BASE_DIR}
    EXCLUDE_FROM_ALL ON
    PATCH_COMMAND
    bash ${CMAKE_CURRENT_SOURCE_DIR}/patch/patch.sh ${CMAKE_CURRENT_SOURCE_DIR}/librdkafka ${CMAKE_CURRENT_SOURCE_DIR}/patch/librdkafka.patch
    CMAKE_ARGS
    -DCMAKE_C_COMPILER=${CMAKE_C_COMPILER}
    -DCMAKE_CXX_COMPILER=${CMAKE_CXX_COMPILER}
    -DCMAKE_LIBRARY_PATH=${librdkafka_LIB_PATH}
    -DWITH_ZSTD=OFF
    -DWITH_SASL=${WITH_SASL}
    -DCMAKE_INSTALL_LIBDIR=lib
    -DCMAKE_INSTALL_PREFIX=<INSTALL_DIR>
    -DRDKAFKA_BUILD_EXAMPLES=OFF
    -DRDKAFKA_BUILD_TESTS=OFF
)

# Build kafkacat
# NOTE: -lssl -lcrypto -lsasl2 was removed from the link flags since they fails the
# linking on centos6. That is because of conflicts between gpdb shipped so and centos6's
# so files, the linker checking won't pass. An alternative fix is to use flag
# '-Wl,-unresolved-symbols=ignore-in-shared-libs', that leads to more so dependencies in
# 'ldd kafkacat' results. We just stripped out those which is what we do in the old release
# pipeline. Hope it is a "safer" choice.
ExternalProject_Add(kafkacat
    GIT_REPOSITORY https://github.com/edenhill/kafkacat
    GIT_TAG 1.5.0
    GIT_SHALLOW ON
    SOURCE_DIR ${PROJECT_SOURCE_DIR}/../3rdparties/kafkacat
    INSTALL_DIR ${GPSS_DEP_BASE_DIR}
    BUILD_IN_SOURCE ON
    EXCLUDE_FROM_ALL ON
    CONFIGURE_COMMAND
    ./configure --clean &&
    LIBS=${GPSS_DEP_BASE_DIR}/lib/libjansson.a
    ./configure --prefix=<INSTALL_DIR>
    --pkg-config-path=${GPSS_DEP_BASE_DIR}/lib/pkgconfig
    --LDFLAGS=-lstdc++  --libdir=${GPSS_DEP_BASE_DIR}/lib
    --enable-avro --no-cache &&
    sed -i -e "s/-lssl//g" -e "s/-lcrypto//g" -e "s/-lsasl2//g" "Makefile.config"
)
add_dependencies(kafkacat avro librdkafka libserdes)
