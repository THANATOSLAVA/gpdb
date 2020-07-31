#!/bin/bash
# gpdb5 ships its own version of krb5.so and openssl so files. That causes
# great trouble when running testing since both rdkafka and test case calls
# kerberos utilities (like kinit). We want to link gpss with gpdb5's libraries
# and set LD_LIBRARY_PATH when running test, but that fails those utilities
# which linked to a older version krb5.so & libssl.so.
# To workaround that, we create a executable with the same and set the
# LD_LIBRARY_PATH before calling the original command.

for cmd in kinit kdestroy kadmin klist kpasswd kvno ktutil kswitch ksu k5srvutil
do
    mv /usr/bin/$cmd /usr/bin/$cmd.org
    echo "#!/bin/sh
LD_LIBRARY_PATH= /usr/bin/$cmd.org \$@" > /usr/bin/$cmd
    chmod +x /usr/bin/$cmd
done
