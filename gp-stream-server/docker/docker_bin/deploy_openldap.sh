#!/bin/bash

source ${GPSS_SRC_PATH}/docker/docker_bin/common.sh

OS=$(platform)

function _start_openldap() {
	sudo cp /usr/share/openldap-servers/DB_CONFIG.example /var/lib/ldap/DB_CONFIG
	sudo chown ldap. /var/lib/ldap/DB_CONFIG

	sudo chown -R ldap /etc/openldap/slapd.d/
	echo 'URI ldap://127.0.0.1/' | sudo tee /etc/openldap/ldap.conf

	mkdir -p ${GPSS_SRC_PATH}/ldap.conf

	sudo nohup /usr/sbin/slapd -u ldap -h "ldap:/// ldapi:///" -d 1 &
	pswd=$(slappasswd -s 123456)
	touch ${GPSS_SRC_PATH}/ldap.conf/chrootpw.ldif
	echo 'dn: olcDatabase={0}config,cn=config
changetype: modify
add: olcRootPW
olcRootPW: '${pswd} > ${GPSS_SRC_PATH}/ldap.conf/chrootpw.ldif

	touch ${GPSS_SRC_PATH}/ldap.conf/chdomain.ldif

	case ${OS} in
	oel7|oel8|Rocky8)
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
	CentOS7)
		echo 'dn: olcDatabase={1}monitor,cn=config
changetype: modify
replace: olcAccess
olcAccess: {0}to * by dn.base="gidNumber=0+uidNumber=0,cn=peercred,cn=external,cn=auth"
  read by dn.base="cn=admin,dc=greenplum,dc=com" read by * none

dn: olcDatabase={2}hdb,cn=config
changetype: modify
replace: olcSuffix
olcSuffix: dc=greenplum,dc=com

dn: olcDatabase={2}hdb,cn=config
changetype: modify
replace: olcRootDN
olcRootDN: cn=admin,dc=greenplum,dc=com

dn: olcDatabase={2}hdb,cn=config
changetype: modify
add: olcRootPW
olcRootPW: '${pswd}'

dn: olcDatabase={2}hdb,cn=config
changetype: modify
add: olcAccess
olcAccess: {0}to attrs=userPassword,shadowLastChange by
  dn="cn=admin,dc=greenplum,dc=com" write by anonymous auth by self write by * none
olcAccess: {1}to dn.base="" by * read
olcAccess: {2}to * by dn="cn=admin,dc=greenplum,dc=com" write by * read' > ${GPSS_SRC_PATH}/ldap.conf/chdomain.ldif
		;;
	CentOS6)
		echo 'dn: olcDatabase={1}monitor,cn=config
changetype: modify
replace: olcAccess
olcAccess: {0}to * by dn.base="gidNumber=0+uidNumber=0,cn=peercred,cn=external,cn=auth"
  read by dn.base="cn=admin,dc=greenplum,dc=com" read by * none

dn: olcDatabase={2}bdb,cn=config
changetype: modify
replace: olcSuffix
olcSuffix: dc=greenplum,dc=com

dn: olcDatabase={2}bdb,cn=config
changetype: modify
replace: olcRootDN
olcRootDN: cn=admin,dc=greenplum,dc=com

dn: olcDatabase={2}bdb,cn=config
changetype: modify
add: olcRootPW
olcRootPW: '${pswd}'

dn: olcDatabase={2}bdb,cn=config
changetype: modify
add: olcAccess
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

	sleep 3
	sudo ldapadd -Y EXTERNAL -H ldapi:/// -f ${GPSS_SRC_PATH}/ldap.conf/chrootpw.ldif

	sudo ldapadd -Y EXTERNAL -H ldapi:/// -f /etc/openldap/schema/core.ldif
	sudo ldapadd -Y EXTERNAL -H ldapi:/// -f /etc/openldap/schema/cosine.ldif
	sudo ldapadd -Y EXTERNAL -H ldapi:/// -f /etc/openldap/schema/nis.ldif
	sudo ldapadd -Y EXTERNAL -H ldapi:/// -f /etc/openldap/schema/inetorgperson.ldif

	sudo ldapmodify -Y EXTERNAL -H ldapi:/// -f ${GPSS_SRC_PATH}/ldap.conf/chdomain.ldif

	sudo ldapadd -x -D cn=admin,dc=greenplum,dc=com -w 123456 -f ${GPSS_SRC_PATH}/ldap.conf/basedomain.ldif
	sudo ldapadd -x -D cn=admin,dc=greenplum,dc=com -w 123456 -f ${GPSS_SRC_PATH}/ldap.conf/ldapdf.ldif
}

main() {
	case ${OS} in
	oel7|oel8|Rocky8|CentOS7|CentOS6)
		# wait ldap start successfully
		while ! _start_openldap ; do
			echo "deploy openldap server failed, try again"
			sleep 1
		done
		echo "deploy openldap server successfully"
		;;
	*)
		echo "The system does not support openldap."
		;;
	esac
}

main