# CMakeLists for creating installation packages.
# Targets:
# install - installs all targets.
# gppkg - builds the gppkg for the current platform.
# gppkg_rpm - build gppkg for centos.
# gppkg_deb - build gppkg for ubuntu.
# etlpkg - build ETL package for the current platform.
# etlpkg_rpm - build ETL rpm package.
# etlpkg_deb - build ETL deb package.
# tarpkg - build tarball which will be released on the pivnet.
# tarpkg_gpdb - build tarball which will be released with gpdb.
# test_utils_tar - build test utility tarball for ABI testing pipeline.
# release_pkg - build the release packages which are passed in the release pipelines.
# It contains all the files need to be uploaded to different locations.
# A typical release package structure looks like below:
# .
# ├── gpdb6
# │   └── gpss-1.5.1-rhel7_x86_64.tar.gz   # released together with gpdb
# ├── gpss-gpdb6-1.5.1-rhel7-x86_64.gppkg  # to pivnet
# ├── gpss-gpdb6-1.5.1-rhel7-x86_64.rpm    # to pivnet
# └── gpss-gpdb6-1.5.1-rhel7-x86_64.tar.gz # to pivnet
#
# Component gpsscomp includes gpss tools and their dependencies.
# All packages contains this component.
install(
    PROGRAMS
    ${CMAKE_CURRENT_BINARY_DIR}/gpss
    ${CMAKE_CURRENT_BINARY_DIR}/gpsscli
    ${CMAKE_CURRENT_BINARY_DIR}/gpkafka
    ${GPSS_DEP_BASE_DIR}/bin/kafkacat
    DESTINATION bin
    COMPONENT gpsscomp)
install(
    FILES
    ${GPSS_DEP_BASE_DIR}/lib/librdkafka.so.1
    ${GPSS_DEP_BASE_DIR}/lib/librdkafka.so
    ${GPSS_DEP_BASE_DIR}/lib/libserdes.so.1
    ${GPSS_DEP_BASE_DIR}/lib/libserdes.so
    DESTINATION lib
    COMPONENT gpsscomp)
# Component extcomp includes the gpdb extensions only.
install(
    FILES
    ${CMAKE_CURRENT_BINARY_DIR}/extensions/common/gpss.so
    ${CMAKE_CURRENT_BINARY_DIR}/extensions/protobuf_fmt/gpfmt_protobuf.so
    ${CMAKE_CURRENT_BINARY_DIR}/extensions/gpfmt_gpss/gpfmt_gpss.so
    DESTINATION lib/postgresql
    COMPONENT extcomp)
install (
    FILES
    ${CMAKE_CURRENT_SOURCE_DIR}/extensions/gpss.gpdb${GP_MAJOR_VERSION}.sql
    RENAME gpss--1.0.sql
    DESTINATION share/postgresql/extension
    COMPONENT extcomp)
install(
    FILES
    ${CMAKE_CURRENT_SOURCE_DIR}/extensions/gpss.control
    DESTINATION share/postgresql/extension
    COMPONENT extcomp)
install (
    FILES
    ${CMAKE_CURRENT_SOURCE_DIR}/extensions/dataflow.gpdb${GP_MAJOR_VERSION}.sql
    RENAME dataflow--1.0.sql
    DESTINATION share/postgresql/extension
    COMPONENT extcomp)
file(GLOB EXAMPLE_FILES ${CMAKE_CURRENT_SOURCE_DIR}/doc/docs/*)
install (
    FILES
    ${EXAMPLE_FILES}
    DESTINATION docs/cli_help/gpss_configs
    COMPONENT extcomp)
install(
    FILES
    ${CMAKE_CURRENT_SOURCE_DIR}/extensions/dataflow.control
    DESTINATION share/postgresql/extension
    COMPONENT extcomp)

file(GLOB GREENPLUM_FDW_SQLS "${CMAKE_CURRENT_SOURCE_DIR}/extensions/greenplum_fdw_${GP_MAJOR_VERSION}/*.sql")
if (NOT ${GP_MAJOR_VERSION} EQUAL 5)
    install(
        FILES
        ${CMAKE_CURRENT_BINARY_DIR}/extensions/greenplum_fdw_${GP_MAJOR_VERSION}/greenplum_fdw.so
        DESTINATION lib/postgresql
        COMPONENT extcomp)
    install(
        FILES
        ${GREENPLUM_FDW_SQLS}
        DESTINATION share/postgresql/extension
        COMPONENT extcomp)
    install(
        FILES
        ${CMAKE_CURRENT_SOURCE_DIR}/extensions/greenplum_fdw_${GP_MAJOR_VERSION}/greenplum_fdw.control
        DESTINATION share/postgresql/extension
        COMPONENT extcomp)
endif()
# Component etlcomp includes the files only needed by the ETL package.
install(
    FILES
    ${CMAKE_CURRENT_BINARY_DIR}/gpss_path.sh
    DESTINATION .
    COMPONENT etlcomp)
# Component tarcomp includes the files only needed by the tarball package.
install(
    PROGRAMS
    ${CMAKE_CURRENT_SOURCE_DIR}/concourse/scripts/install_gpdb_component
    DESTINATION .
    COMPONENT tarcomp)
# Component license
install(
    FILES
    ${CMAKE_CURRENT_SOURCE_DIR}/gppkg/open_source_licenses.txt
    RENAME
    open_source_license_VMware_Tanzu_Greenplum_Streaming_Server_${GPSS_VERSION}_GA.txt
    DESTINATION .
    COMPONENT license)

# Set package information
set(CPACK_PACKAGE_DESCRIPTION_SUMMARY "Greenplum-DB-STREAM-SERVER")
set(CPACK_PACKAGE_DESCRIPTION "Greenplum Database Stream Server")
set(CPACK_RPM_PACKAGE_LICENSE "VMware Software EULA")
set(CMAKE_PROJECT_HOMEPAGE_URL "https://network.pivotal.io/products/greenplum-streaming-server/")
set(CPACK_PACKAGE_CONTACT "VMware")

# Use component to do packaging
set(CPACK_ARCHIVE_COMPONENT_INSTALL ON)
set(CPACK_COMPONENTS_ALL_IN_ONE_PACKAGE ON)
# Very important to make the component install work.
set(CPACK_RPM_COMPONENT_INSTALL ON)
set(CPACK_DEB_COMPONENT_INSTALL ON)

#set(CPACK_RPM_GPSSPKG_PACKAGE_AUTOREQPROV FALSE)
# cpack BUG! Below is not working
# See https://gitlab.kitware.com/cmake/cmake/-/issues/19244
# Workaround
set(CPACK_RPM_PACKAGE_AUTOREQPROV " no")
# Don't add 'build-id' into the rpm.
set(CPACK_RPM_SPEC_MORE_DEFINE "%define _build_id_links none")

include(CPack)

# Target to create gppkg pakcage
set(GPPKG_ARCH ${CMAKE_SYSTEM_PROCESSOR})
if(${DISTRO_NAME} STREQUAL "centos6")
    set(GPPKG_OS rhel6)
elseif(${DISTRO_NAME} STREQUAL "centos7")
    set(GPPKG_OS rhel7)
elseif(${DISTRO_NAME} STREQUAL "centos8")
    set(GPPKG_OS rhel8)
elseif(${DISTRO_NAME} STREQUAL "centos9")
    set(GPPKG_OS rhel9)
elseif(${DISTRO_NAME} STREQUAL "ubuntu1804")
    set(GPPKG_OS "ubuntu18.04")
elseif(${DISTRO_NAME} STREQUAL "photon3")
    set(GPPKG_OS photon3)
elseif(${DISTRO_NAME} STREQUAL "rocky8")
    set(GPPKG_OS rocky8)
elseif(${DISTRO_NAME} STREQUAL "rocky9")
    set(GPPKG_OS rocky9)
elseif(${DISTRO_NAME} STREQUAL "oel8")
    set(GPPKG_OS oel8)
elseif(${DISTRO_NAME} STREQUAL "oel9")
    set(GPPKG_OS oel9)
else()
    set(GPPKG_OS linux)
endif()
# The package inside the gppkg cannto have '-' which cause failures to uninstall the
# gppkg. We use '_' instead, which only needed in the deskbuid. For the formal release,
# there is no "-" in the version string.
string(REPLACE "-" "_" GPPKG_GPSSVER ${GPSS_VERSION})
set(GPPKG_GPVER gpdb${GP_MAJOR_VERSION})
set(CPACK_PACKAGE_VERSION ${GPPKG_GPSSVER})

# Prepare config files
configure_file(${CMAKE_CURRENT_SOURCE_DIR}/gppkg/gppkg_spec.yml.in gppkg_spec.yml @ONLY)
configure_file(${CMAKE_CURRENT_SOURCE_DIR}/gppkg/gppkg_spec_v2.yml.in gppkg_spec_v2.yml @ONLY)
configure_file(${CMAKE_CURRENT_SOURCE_DIR}/gppkg/gpss_path.sh.in gpss_path.sh @ONLY)
configure_file(${CMAKE_CURRENT_SOURCE_DIR}/gppkg/postinst.in postinst @ONLY)
configure_file(${CMAKE_CURRENT_SOURCE_DIR}/gppkg/postrm.in postrm @ONLY)

# Set file name
set(PACK_ALL_DEB_FILE_NAME gpss-${GPPKG_GPSSVER}-${CMAKE_SYSTEM_PROCESSOR})
set(PACK_ALL_RPM_FILE_NAME gpss-${GPPKG_GPSSVER}.${CMAKE_SYSTEM_PROCESSOR})
set(PACK_ALL_GPPKG_FILE_NAME gpss-${GPPKG_GPVER}-${GPPKG_GPSSVER}-${GPPKG_OS}-${GPPKG_ARCH})
set(PACK_ALL_TAR_FILE_NAME gpss-${GPPKG_GPVER}-${GPPKG_GPSSVER}-${GPPKG_OS}-${CMAKE_SYSTEM_PROCESSOR})
set(PACK_ALL_TAR_GPDB_FILE_NAME gpss-${GPPKG_GPSSVER}-${GPPKG_OS}_${CMAKE_SYSTEM_PROCESSOR})
set(PACK_ETL_FILE_NAME gpss-${GPPKG_GPVER}-${GPPKG_GPSSVER}-${GPPKG_OS}-${GPPKG_ARCH})
# Command for make packages
# The full package
# NOTE: The strange CPACK_RPM_PACKAGE_PROVIDES here is to work around a cpack bug:
# https://gitlab.kitware.com/cmake/cmake/-/issues/21345
set(CPACK_RPM_GPSSPKG_PACKAGE_PROVIDES "/bin/sh")
set(PACK_COMMAND_ALL_RPM cpack -G RPM
    -D CPACK_RPM_PACKAGE_VERSION=${GPPKG_GPSSVER}
    -D "CPACK_COMPONENTS_ALL=\"gpsscomp\;extcomp\;license\""
    -D CPACK_RPM_FILE_NAME=${PACK_ALL_RPM_FILE_NAME}.rpm
    -D CPACK_RPM_PACKAGE_PROVIDES="/bin/sh")
set(PACK_COMMAND_ALL_DEB cpack -G DEB
    -D CPACK_PACKAGING_INSTALL_PREFIX="./"
    -D "CPACK_COMPONENTS_ALL=\"gpsscomp\;extcomp\;license\""
    # The gppgk seems not handling the dependencies well. Only add
    # the ssl dependencies to the etl deb.
    #-D CPACK_DEBIAN_PACKAGE_DEPENDS="libssl1.1,libsasl2-2"
    -D CPACK_DEBIAN_FILE_NAME=${PACK_ALL_DEB_FILE_NAME}.deb)
set(PACK_COMMAND_ALL_TAR cpack -G TGZ
    -D CPACK_PACKAGING_INSTALL_PREFIX="/${PACK_ALL_TAR_FILE_NAME}"
    -D "CPACK_COMPONENTS_ALL=\"gpsscomp\;extcomp\;tarcomp\;license\""
    -D CPACK_ARCHIVE_FILE_NAME=${PACK_ALL_TAR_FILE_NAME})
# The contents of PACK_COMMAND_ALL_TAR_GPDB and PACK_COMMAND_ALL_TAR are similiar.
# The difference is structure inside tarball and the file name.
set(PACK_COMMAND_ALL_TAR_GPDB cpack -G TGZ
    -D "CPACK_COMPONENTS_ALL=\"gpsscomp\;extcomp\;tarcomp\;license\""
    -D CPACK_ARCHIVE_FILE_NAME=${PACK_ALL_TAR_GPDB_FILE_NAME})

if(${DISTRO_NAME} MATCHES "centos.*")
    set(PACK_RPM_DEPENDS "krb5-libs,libcom_err,openssl,cyrus-sasl-lib")
elseif(${DISTRO_NAME} MATCHES "photon.*")
    set(PACK_RPM_DEPENDS "krb5,openssl,cyrus-sasl")
else()
    message(STATUS "Skip set rpm dependiences variable.")
endif()

# The ETL package
set(PACK_COMMAND_ETL_RPM
    cpack -G RPM -D "CPACK_COMPONENTS_ALL=\"gpsscomp\;etlcomp\;license\""
    -D CPACK_RPM_PACKAGE_VERSION=${GPPKG_GPSSVER}
    -D CPACK_RPM_FILE_NAME=${PACK_ETL_FILE_NAME}.rpm
    -D CPACK_RPM_PACKAGE_REQUIRES=${PACK_RPM_DEPENDS}
    -D CPACK_PACKAGING_INSTALL_PREFIX="/usr/local/gpss-${GPPKG_GPSSVER}"
    -D CPACK_RPM_POST_INSTALL_SCRIPT_FILE="${CMAKE_CURRENT_SOURCE_DIR}/gppkg/rpm_post_install"
    -D CPACK_RPM_POST_UNINSTALL_SCRIPT_FILE="${CMAKE_CURRENT_SOURCE_DIR}/gppkg/rpm_post_uninstall")
set(PACK_COMMAND_ETL_DEB
    cpack -G DEB -D "CPACK_COMPONENTS_ALL=\"gpsscomp\;etlcomp\;license\""
    -D CPACK_DEBIAN_FILE_NAME=${PACK_ETL_FILE_NAME}.deb
    -D CPACK_DEBIAN_PACKAGE_DEPENDS="libssl1.1,libsasl2-2"
    -D CPACK_PACKAGING_INSTALL_PREFIX="/usr/local/gpss-${GPPKG_GPSSVER}"
    -D "CPACK_DEBIAN_PACKAGE_CONTROL_EXTRA=\"postinst\;postrm\"")

if (${GP_MAJOR_VERSION} EQUAL 7)
    add_custom_target(gppkg_v2
        COMMAND
        ${CMAKE_COMMAND} -E rm -rf gppkg_v2 ${PACK_ALL_GPPKG_FILE_NAME}.gppkg &&
        ${CMAKE_COMMAND} -E make_directory gppkg_v2 &&
        ${CMAKE_COMMAND} -DCMAKE_INSTALL_PREFIX=${CMAKE_CURRENT_BINARY_DIR}/gppkg_v2 -DCMAKE_INSTALL_COMPONENT=gpsscomp -P cmake_install.cmake &&
        ${CMAKE_COMMAND} -DCMAKE_INSTALL_PREFIX=${CMAKE_CURRENT_BINARY_DIR}/gppkg_v2 -DCMAKE_INSTALL_COMPONENT=extcomp -P cmake_install.cmake &&
        ${CMAKE_COMMAND} -DCMAKE_INSTALL_PREFIX=${CMAKE_CURRENT_BINARY_DIR}/gppkg_v2 -DCMAKE_INSTALL_COMPONENT=license -P cmake_install.cmake &&
        ${PG_BIN_DIR}/gppkg build --input gppkg_v2 --config gppkg_spec_v2.yml --output "${PACK_ALL_GPPKG_FILE_NAME}.gppkg")
else()
    # GPDB5 gppkg doesn't support '--filename'
    add_custom_target(gppkg_rpm
        COMMAND
        ${PACK_COMMAND_ALL_RPM} &&
        ${CMAKE_COMMAND} -E rm -rf gppkg_rpm &&
        ${CMAKE_COMMAND} -E make_directory gppkg_rpm &&
        ${CMAKE_COMMAND} -E copy gppkg_spec.yml ${PACK_ALL_RPM_FILE_NAME}.rpm gppkg_rpm &&
        ${PG_BIN_DIR}/gppkg --build gppkg_rpm &&
        ${CMAKE_COMMAND} -E rename "gpss-${GPPKG_GPSSVER}-${GPPKG_OS}-${GPPKG_ARCH}.gppkg" "${PACK_ALL_GPPKG_FILE_NAME}.gppkg")
    add_custom_target(gppkg_deb
        COMMAND
        ${PACK_COMMAND_ALL_DEB} &&
        ${CMAKE_COMMAND} -E rm -rf gppkg_deb &&
        ${CMAKE_COMMAND} -E make_directory gppkg_deb &&
        ${CMAKE_COMMAND} -E copy gppkg_spec.yml ${PACK_ALL_DEB_FILE_NAME}.deb gppkg_deb &&
        ${PG_BIN_DIR}/gppkg --build gppkg_deb &&
        ${CMAKE_COMMAND} -E rename "gpss-${GPPKG_GPSSVER}-${GPPKG_OS}-${GPPKG_ARCH}.gppkg" "${PACK_ALL_GPPKG_FILE_NAME}.gppkg")
endif()

add_custom_target(tarpkg COMMAND ${PACK_COMMAND_ALL_TAR})
add_custom_target(tarpkg_gpdb COMMAND ${PACK_COMMAND_ALL_TAR_GPDB})
add_custom_target(etlpkg_rpm COMMAND ${PACK_COMMAND_ETL_RPM})
add_custom_target(etlpkg_deb COMMAND ${PACK_COMMAND_ETL_DEB})

# Build the specific package only for our supported platform
if(${DISTRO_NAME} MATCHES "centos.*" OR ${DISTRO_NAME} MATCHES "photon.*" OR ${DISTRO_NAME} MATCHES "rocky.*" OR ${DISTRO_NAME} MATCHES "oel.*")
    if (${GP_MAJOR_VERSION} EQUAL 7)
        add_custom_target(gppkg DEPENDS gppkg_v2)
    else()
        add_custom_target(gppkg DEPENDS gppkg_rpm)
    endif()
    add_custom_target(etlpkg DEPENDS etlpkg_rpm)
elseif(${DISTRO_NAME} MATCHES "ubuntu.*")
    if (${GP_MAJOR_VERSION} EQUAL 7)
        add_custom_target(gppkg DEPENDS gppkg_v2)
    else()
        add_custom_target(gppkg DEPENDS gppkg_deb)
    endif()
    add_custom_target(etlpkg DEPENDS etlpkg_deb)
else()
    add_custom_target(gppkg
        COMMAND
        ${CMAKE_COMMAND} -E echo "Cannot identify the gppkg type (rpm/deb). Please build the specific target (gppkg_rpm/gppkg_deb) directly." &&
        ${CMAKE_COMMAND} -E false
        VERBATIM)
    add_custom_target(etlpkg
        COMMAND
        ${CMAKE_COMMAND} -E echo "Cannot identify the gppkg type (rpm/deb). Please build the specific target (etlpkg_rpm/etlpkg_deb) directly." &&
        ${CMAKE_COMMAND} -E false
        VERBATIM)
endif()

# Copy all files to pkg directory for release pipeline
set(tarpkg_FILE_NAME ${PACK_ALL_TAR_FILE_NAME}.tar.gz)
set(tarpkg_gpdb_FILE_NAME ${PACK_ALL_TAR_GPDB_FILE_NAME}.tar.gz)
set(gppkg_FILE_NAME ${PACK_ALL_GPPKG_FILE_NAME}.gppkg)

if(${DISTRO_NAME} STREQUAL "centos6")
    set(etlpkg_FILE_NAME ${PACK_ETL_FILE_NAME}.rpm)
    set(rel_DIR ${CMAKE_CURRENT_BINARY_DIR}/RHEL6)
elseif(${DISTRO_NAME} STREQUAL "centos7")
    set(etlpkg_FILE_NAME ${PACK_ETL_FILE_NAME}.rpm)
    set(rel_DIR ${CMAKE_CURRENT_BINARY_DIR}/RHEL7)
elseif(${DISTRO_NAME} STREQUAL "centos8")
    set(etlpkg_FILE_NAME ${PACK_ETL_FILE_NAME}.rpm)
    set(rel_DIR ${CMAKE_CURRENT_BINARY_DIR}/RHEL8)
elseif(${DISTRO_NAME} STREQUAL "centos9")
    set(etlpkg_FILE_NAME ${PACK_ETL_FILE_NAME}.rpm)
    set(rel_DIR ${CMAKE_CURRENT_BINARY_DIR}/RHEL9)
elseif(${DISTRO_NAME} STREQUAL "photon3")
    set(etlpkg_FILE_NAME ${PACK_ETL_FILE_NAME}.rpm)
    set(rel_DIR ${CMAKE_CURRENT_BINARY_DIR}/PHOTON3)
elseif(${DISTRO_NAME} STREQUAL "rocky8")
    set(etlpkg_FILE_NAME ${PACK_ETL_FILE_NAME}.rpm)
    set(rel_DIR ${CMAKE_CURRENT_BINARY_DIR}/ROCKY8)
elseif(${DISTRO_NAME} STREQUAL "rocky9")
    set(etlpkg_FILE_NAME ${PACK_ETL_FILE_NAME}.rpm)
    set(rel_DIR ${CMAKE_CURRENT_BINARY_DIR}/ROCKY9)
elseif(${DISTRO_NAME} STREQUAL "oel8")
    set(etlpkg_FILE_NAME ${PACK_ETL_FILE_NAME}.rpm)
    set(rel_DIR ${CMAKE_CURRENT_BINARY_DIR}/OEL8)
elseif(${DISTRO_NAME} STREQUAL "oel9")
    set(etlpkg_FILE_NAME ${PACK_ETL_FILE_NAME}.rpm)
    set(rel_DIR ${CMAKE_CURRENT_BINARY_DIR}/OEL9)
elseif(${DISTRO_NAME} STREQUAL "ubuntu1804")
    set(etlpkg_FILE_NAME ${PACK_ETL_FILE_NAME}.deb)
    set(rel_DIR ${CMAKE_CURRENT_BINARY_DIR}/UBUNTU1804)
endif()

if(${DISTRO_NAME} MATCHES "centos" OR ${DISTRO_NAME} MATCHES "ubuntu" OR ${DISTRO_NAME} MATCHES "photon" OR ${DISTRO_NAME} MATCHES "rocky" OR ${DISTRO_NAME} MATCHES "oel")
add_custom_target(release_pkg
    COMMAND
    ${CMAKE_COMMAND} -E rm -rf ${rel_DIR} &&
    ${CMAKE_COMMAND} -E make_directory ${rel_DIR}/${GPPKG_GPVER} &&
    ${CMAKE_COMMAND} -E copy ${tarpkg_FILE_NAME} ${gppkg_FILE_NAME} ${etlpkg_FILE_NAME} ${rel_DIR} &&
    ${CMAKE_COMMAND} -E copy ${tarpkg_gpdb_FILE_NAME} ${rel_DIR}/${GPPKG_GPVER}/ &&
    ${CMAKE_COMMAND} -E tar czv release_${GPPKG_GPVER}-${GPPKG_GPSSVER}-${GPPKG_OS}.tar.gz ${rel_DIR}
    DEPENDS gppkg etlpkg tarpkg tarpkg_gpdb)
else()
add_custom_target(release_pkg
    COMMAND
    ${CMAKE_COMMAND} -E echo "Cannot build release package from current system." &&
    ${CMAKE_COMMAND} -E false
    VERBATIM)
endif()


# Pack test_utils for the abi testing pipeline
add_custom_target(test_utils_tar
    COMMAND
    ${CMAKE_COMMAND} -E rm -rf test_utils &&
    ${CMAKE_COMMAND} -E make_directory test_utils &&
    ${CMAKE_COMMAND} -E copy ${CMAKE_CURRENT_SOURCE_DIR}/extensions/gpfmt_gpss/regress/avro_fmt/avro_datagen test_utils &&
    ${CMAKE_COMMAND} -E copy ${CMAKE_CURRENT_SOURCE_DIR}/extensions/gpfmt_gpss/regress/delimiter_fmt/delimiter_datagen test_utils &&
    ${CMAKE_COMMAND} -E copy ${CMAKE_CURRENT_SOURCE_DIR}/extensions/gpfmt_gpss/regress/delimiter_fmt/delimiter_datagen_multi_line_with_quote_huge_data test_utils &&
    ${CMAKE_COMMAND} -E copy ${CMAKE_CURRENT_SOURCE_DIR}/extensions/gpfmt_gpss/regress/delimiter_fmt/delimiter_datagen_multi_line_without_quote_huge_data test_utils &&
    ${CMAKE_COMMAND} -E copy ${CMAKE_CURRENT_SOURCE_DIR}/extensions/gpfmt_gpss/regress/text_fmt/text_datagen test_utils &&
    ${CMAKE_COMMAND} -E copy ${CMAKE_CURRENT_BINARY_DIR}/extensions/protobuf_fmt/protobuf_datagen test_utils &&
    ${CMAKE_COMMAND} -E copy ${CMAKE_CURRENT_BINARY_DIR}/extensions/customfmt_example.so test_utils &&
    ${CMAKE_COMMAND} -E copy ${CMAKE_CURRENT_BINARY_DIR}/gpss.test test_utils &&
    pushd test_utils &&
    ${CMAKE_COMMAND} -E tar czf ../test_utilities.tar.gz * &&
    popd
    DEPENDS avro_datagen delimiter_datagen delimiter_datagen_multi_line_with_quote_huge_data delimiter_datagen_multi_line_without_quote_huge_data text_datagen protobuf_datagen gpss.test customfmt_example)
