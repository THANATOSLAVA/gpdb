#!/bin/bash

source ${GPSS_SRC_PATH}/docker/docker_bin/common.sh

OS=$(platform)
echo "OS platform is: ${OS}"

# Add cleanup function at the beginning
function _cleanup_openldap() {
	echo "Cleaning up OpenLDAP..."
	sudo pkill -9 slapd 2>/dev/null || true
	sleep 2
	sudo rm -rf /etc/openldap/slapd.d/*
	sudo rm -rf /var/lib/ldap/*
	
	# Reinitialize slapd.d from scratch
	sudo cp -r /etc/openldap/slapd.d.rpmnew/* /etc/openldap/slapd.d/ 2>/dev/null || {
		sudo slaptest -f /etc/openldap/slapd.conf -F /etc/openldap/slapd.d/ 2>/dev/null || true
	}
	
	if [ -f /usr/share/openldap-servers/DB_CONFIG.example ]; then
		sudo cp /usr/share/openldap-servers/DB_CONFIG.example /var/lib/ldap/DB_CONFIG
	fi
	
	rm -rf ${GPSS_SRC_PATH}/ldap.conf
	sudo chown -R ldap:ldap /var/lib/ldap
	sudo chown -R ldap:ldap /etc/openldap/slapd.d
	
	echo "Cleanup completed"
}

function _start_openldap() {
	sudo cp /usr/share/openldap-servers/DB_CONFIG.example /var/lib/ldap/DB_CONFIG
	sudo chown ldap. /var/lib/ldap/DB_CONFIG

	sudo chown -R ldap /etc/openldap/slapd.d/
	echo 'URI ldap://127.0.0.1/' | sudo tee /etc/openldap/ldap.conf

	mkdir -p ${GPSS_SRC_PATH}/ldap.conf

	sudo nohup /usr/sbin/slapd -u ldap -h "ldap:/// ldapi:///" -d 1 &
	# Wait for slapd to actually start
	echo "Waiting for slapd to start..."
	for i in {1..30}; do
		if sudo ldapsearch -Y EXTERNAL -H ldapi:/// -b "cn=config" -s base >/dev/null 2>&1; then
			echo "slapd is ready"
			break
		fi
		if [ $i -eq 30 ]; then
			echo "ERROR: slapd failed to start within 30 seconds"
			return 1
		fi
		sleep 1
	done
	
	pswd=$(slappasswd -s 123456)
	touch ${GPSS_SRC_PATH}/ldap.conf/chrootpw.ldif
	echo 'dn: olcDatabase={0}config,cn=config
changetype: modify
replace: olcRootPW
olcRootPW: '${pswd} > ${GPSS_SRC_PATH}/ldap.conf/chrootpw.ldif
	touch ${GPSS_SRC_PATH}/ldap.conf/chdomain.ldif

case ${OS} in
oel7|CentOS7|CentOS6)
	# Oracle/CentOS 7 and 6 use HDB/BDB backends
	if [[ "${OS}" == "CentOS6" ]]; then
		DB_BACKEND="bdb"
	else
		DB_BACKEND="hdb"
	fi
	
	echo 'dn: olcDatabase={1}monitor,cn=config
changetype: modify
replace: olcAccess
olcAccess: {0}to * by dn.base="gidNumber=0+uidNumber=0,cn=peercred,cn=external,cn=auth"
  read by dn.base="cn=admin,dc=greenplum,dc=com" read by * none

dn: olcDatabase={2}'${DB_BACKEND}',cn=config
changetype: modify
replace: olcSuffix
olcSuffix: dc=greenplum,dc=com

dn: olcDatabase={2}'${DB_BACKEND}',cn=config
changetype: modify
replace: olcRootDN
olcRootDN: cn=admin,dc=greenplum,dc=com

dn: olcDatabase={2}'${DB_BACKEND}',cn=config
changetype: modify
replace: olcRootPW
olcRootPW: '${pswd}'

dn: olcDatabase={2}'${DB_BACKEND}',cn=config
changetype: modify
replace: olcAccess
olcAccess: {0}to attrs=userPassword,shadowLastChange by
  dn="cn=admin,dc=greenplum,dc=com" write by anonymous auth by self write by * none
olcAccess: {1}to dn.base="" by * read
olcAccess: {2}to * by dn="cn=admin,dc=greenplum,dc=com" write by * read' > ${GPSS_SRC_PATH}/ldap.conf/chdomain.ldif
	;;
oel8|Rocky8)
	# Oracle/Rocky 8+ use MDB backend
	echo 'dn: olcDatabase={1}monitor,cn=config
changetype: modify
replace: olcAccess
olcAccess: {0}to * by dn.base="gidNumber=0+uidNumber=0,cn=peercred,cn=external,cn=auth"
  read by dn.base="cn=admin,dc=greenplum,dc=com" read by * none

dn: olcDatabase={2}mdb,cn=config
changetype: modify
replace: olcSuffix
olcSuffix: dc=greenplum,dc=com

dn: olcDatabase={2}mdb,cn=config
changetype: modify
replace: olcRootDN
olcRootDN: cn=admin,dc=greenplum,dc=com

dn: olcDatabase={2}mdb,cn=config
changetype: modify
replace: olcRootPW
olcRootPW: '${pswd}'

dn: olcDatabase={2}mdb,cn=config
changetype: modify
replace: olcAccess
olcAccess: {0}to attrs=userPassword,shadowLastChange by
  dn="cn=admin,dc=greenplum,dc=com" write by anonymous auth by self write by * none
olcAccess: {1}to dn.base="" by * read
olcAccess: {2}to * by dn="cn=admin,dc=greenplum,dc=com" write by * read' > ${GPSS_SRC_PATH}/ldap.conf/chdomain.ldif
	;;
*)
	;;
esac

	touch ${GPSS_SRC_PATH}/ldap.conf/basedomain.ldif
	echo 'dn: dc=greenplum,dc=com
objectClass: top
objectClass: dcObject
objectclass: organization
o: GREENPLUM.COM
dc: greenplum

dn: cn=admin,dc=greenplum,dc=com
objectClass: organizationalRole
cn: Manager

dn: ou=people,dc=greenplum,dc=com
objectClass: organizationalUnit
ou: people

dn: ou=group,dc=greenplum,dc=com
objectClass: organizationalUnit
ou: group' > ${GPSS_SRC_PATH}/ldap.conf/basedomain.ldif

	touch ${GPSS_SRC_PATH}/ldap.conf/ldapdf.ldif
	echo 'dn: uid=df,ou=people,dc=greenplum,dc=com
objectClass: inetOrgPerson
objectClass: posixAccount
objectClass: shadowAccount
uid: df
cn: df
sn: df
userPassword: '${pswd}'
loginShell: /bin/bash
uidNumber: 1000
gidNumber: 1000
mail: df@greenplum.com
homeDirectory: /home/users/ada

dn: cn=Secretary,ou=group,dc=greenplum,dc=com
objectClass: posixGroup
cn: Secretary
gidNumber: 1000
memberUid: df' > ${GPSS_SRC_PATH}/ldap.conf/ldapdf.ldif

	# Set root password for config database
	sudo ldapmodify -Y EXTERNAL -H ldapi:/// -f ${GPSS_SRC_PATH}/ldap.conf/chrootpw.ldif || return 1

	if sudo ldapsearch -Y EXTERNAL -H ldapi:/// -b "cn=schema,cn=config" "(cn=*core)" dn 2>/dev/null | grep -q "dn: cn={0}core"; then
		echo "Schema core already loaded, skipping..."
	else
		sudo ldapadd -Y EXTERNAL -H ldapi:/// -f /etc/openldap/schema/core.ldif || return 1
	fi
	sudo ldapadd -Y EXTERNAL -H ldapi:/// -f /etc/openldap/schema/cosine.ldif || return 1
	sudo ldapadd -Y EXTERNAL -H ldapi:/// -f /etc/openldap/schema/nis.ldif || return 1
	sudo ldapadd -Y EXTERNAL -H ldapi:/// -f /etc/openldap/schema/inetorgperson.ldif || return 1

	sudo ldapmodify -Y EXTERNAL -H ldapi:/// -f ${GPSS_SRC_PATH}/ldap.conf/chdomain.ldif || return 1

	sudo ldapadd -x -D cn=admin,dc=greenplum,dc=com -w 123456 -f ${GPSS_SRC_PATH}/ldap.conf/basedomain.ldif || return 1
	sudo ldapadd -x -D cn=admin,dc=greenplum,dc=com -w 123456 -f ${GPSS_SRC_PATH}/ldap.conf/ldapdf.ldif || return 1
	
	return 0
}

main() {
	case ${OS} in
	oel7|oel8|Rocky8|CentOS7|CentOS6)
		# wait ldap start successfully
		MAX_RETRIES=10
		RETRY_COUNT=0
		while ! _start_openldap ; do
			RETRY_COUNT=$((RETRY_COUNT + 1))
			if [ $RETRY_COUNT -ge $MAX_RETRIES ]; then
				echo "ERROR: Failed to deploy OpenLDAP after $MAX_RETRIES attempts"
				exit 1
			fi
			echo "deploy openldap server failed (attempt $RETRY_COUNT/$MAX_RETRIES), retrying..."
			
			_cleanup_openldap
			sleep 2
		done
		echo "deploy openldap server successfully"
		;;
	*)
		echo "The system does not support openldap."
		;;
	esac
}

main