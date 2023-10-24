# Cmake utility to identify the distribution names. Currently Below distributions
# can be identified:
# - centos6
# - centos7
# - centos8
# - rocky8
# - unbuntu18
include_guard()

set(DISTRO_NAME "" CACHE STRING "Distribution name of current build environment")

if(NOT DISTRO_NAME)
    SET(DISTRO_NAME unknown)
    if(EXISTS "/etc/redhat-release")
        file(READ /etc/redhat-release rh_release)
        string(REGEX MATCH "CentOS release 6.*" matched6 "${rh_release}")
        string(REGEX MATCH "CentOS Linux release 7.*" matched7 "${rh_release}")
        string(REGEX MATCH "Red Hat Enterprise Linux.*release 8.*" matched_rhel8 "${rh_release}")
        string(REGEX MATCH "Red Hat Enterprise Linux.*release 7.*" matched_rhel7 "${rh_release}")
        string(REGEX MATCH "CentOS Linux release 8.*" matched_centos8 "${rh_release}")
        string(REGEX MATCH "Rocky Linux release 8.*" matched_rocky8 "${rh_release}")
        string(REGEX MATCH "Red Hat Enterprise Linux release 9.*" matched_rhel9 "${rh_release}")
        string(REGEX MATCH "Rocky Linux release 9.*" matched_rocky9 "${rh_release}")
        if (matched6)
            set(DISTRO_NAME centos6)
        elseif(matched7 OR matched_rhel7)
            set(DISTRO_NAME centos7)
        elseif(matched_rhel8 OR matched_centos8)
            set(DISTRO_NAME centos8)
        elseif(matched_rhel9)
            set(DISTRO_NAME centos9)
        elseif(matched_rocky9)
            set(DISTRO_NAME rocky9)
        elseif(matched_rocky8)
            set(DISTRO_NAME rocky8)
        endif()
    endif()
    
    if(EXISTS "/etc/os-release")
        file(READ /etc/os-release os_release)
        string(REGEX MATCH "ID=ubuntu" isubuntu "${os_release}")
        string(REGEX MATCH "VERSION_ID=\"18.04\"" matched1804 "${os_release}")
        if (isubuntu AND matched1804)
            SET(DISTRO_NAME ubuntu1804)
        endif()

        string(REGEX MATCH "ID=photon" isphoton "${os_release}")
        string(REGEX MATCH "VERSION_ID=3.0" matched30 "${os_release}")

        string(REGEX MATCH "ID=\"ol\"" isol "${os_release}")
        string(REGEX MATCH "VERSION_ID=\"8.*" matched8 "${os_release}")
        string(REGEX MATCH "VERSION_ID=\"9.*" matched9 "${os_release}")
        if (isol AND matched8)
            SET(DISTRO_NAME oel8)
        elseif(isol AND matched9)
            set(DISTRO_NAME oel9)
        endif()
    endif()
endif()

message(STATUS "The Pipeline's DISTRO_NAME is ${DISTRO_NAME}")
