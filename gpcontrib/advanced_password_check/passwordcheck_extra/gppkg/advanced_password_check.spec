Summary:        Advanced password check greenplum database 
License:        GPLv2       
Name:           advanced_password_check
Version:        %{apc_ver}
Release:        %{apc_rel}
Group:          Development/Tools
Prefix:         /temp
AutoReq:        no
AutoProv:       no
Provides:       apc = %{apc_ver}

%description
The advanced password check package for Greenplum Database.

%install
mkdir -p %{buildroot}/temp
make -C %{apc_dir} install DESTDIR=%{buildroot}/temp bindir=/bin libdir=/lib/postgresql pkglibdir=/lib/postgresql datadir=/share/postgresql USE_PGXS=1

%files
/temp