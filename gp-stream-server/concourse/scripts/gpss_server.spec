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

#Requires: openssl-devel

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
mkdir -p %{buildroot}%{bin_gpss}
cp -R * %{buildroot}%{bin_gpss}

# Disable build root policy trying to generate %.pyo/%.pyc
exit 0

%files
%{bin_gpss}
%doc open_source_license_VMware_Tanzu_Greenplum_Streaming_Server_%{gpss_version}_GA.txt

%clean
rm -rf %{buildroot}

%post
# handle properly if /usr/local/gpss already exists
ln -sfT $RPM_INSTALL_PREFIX/%{name}-%{gpss_version} $RPM_INSTALL_PREFIX/%{name} || true
# Update gpss_path.sh for ${bin_gpss}
sed -i -e "1 s~^\(GPSS_HOME=\).*~\1$RPM_INSTALL_PREFIX/%{name}-%{gpss_version}~" $RPM_INSTALL_PREFIX/%{name}-%{gpss_version}/gpss_path.sh

%postun
if [[ $(readlink $RPM_INSTALL_PREFIX/%{name}) == $RPM_INSTALL_PREFIX/%{name}-%{gpss_version} ]]; then
  unlink $RPM_INSTALL_PREFIX/%{name}
fi