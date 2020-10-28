Name: %{gpss_name}
Version: %{rpm_gpss_version}
Release: %{gpss_release}
Summary: %{gpss_summary}
License: %{gpss_license}
URL: %{gpss_url}
BuildArch: %{gpss_buildarch}
Source0: gpss.tar.gz
Prefix: %{gpss_prefix}
Provides: /bin/sh

# Override the built rpm filename to use version string with "-"s
# For reference, the original _rpmfilename:
# %%{ARCH}/%%{NAME}-%%{VERSION}-%%{RELEASE}.%%{ARCH}.rpm
%define _rpmfilename %%{ARCH}/%%{NAME}-%{gpss_version}-%%{RELEASE}.%%{ARCH}.rpm

# Disable automatic dependency processing both for requirements and provides
AutoReqProv: no

#Requires: openssh

%define bin_gpss %{prefix}/%{name}-%{gpss_version}
%description
%{gpss_description}

%prep
# If the rpm_gpss_version macro is not defined, it gets interpreted as a literal string
#  The multiple '%' is needed to escape the macro
if [ %{rpm_gpss_version} = '%%{rpm_gpss_version}' ] ; then
  echo "The macro (variable) rpm_gpss_version must be supplied as rpmbuild ... --define='rpm_gpss_version [VERSION]'"
  exit 1
fi
if [ %{gpss_version} = '%%{gpss_version}' ] ; then
  echo "The macro (variable) gpss_version must be supplied as rpmbuild ... --define='gpss_version [VERSION]'"
  exit 1
fi

%setup -q -c -n %{name}-%{gpss_version}

%install
rm -rf %{buildroot}
mkdir -p %{buildroot}/tmp
cp -av bin lib share open_source_license*.txt %{buildroot}/tmp

# Disable build root policy trying to generate %.pyo/%.pyc
exit 0

%files
/tmp/bin
/tmp/lib
/tmp/share
%doc /tmp/open_source_license_VMware_Tanzu_Greenplum_Streaming_Server_%{gpss_version}_GA.txt

%clean
rm -rf %{buildroot}
