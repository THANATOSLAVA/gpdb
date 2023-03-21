#!/usr/bin/env bash

hba=$(psql -d postgres -X -t -c "show data_directory")/pg_hba.conf

user_name=$1
remove=$2

if [ -z "$user_name" ]
then
   echo "Database username must be provided"
   exit 1
fi

if [ -z "$remove" ]
then
	echo "local all ${user_name} md5" >> ${hba}
else
	sed -i.bak "/local all ${user_name} md5/d" ${hba}
fi
