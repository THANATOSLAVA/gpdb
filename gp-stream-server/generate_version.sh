#!/bin/sh
echo "package kafkaload" > ./kafkaload/version.go
echo "" >> ./kafkaload/version.go
echo "const VERSION=\"$(./getversion)\"">> ./kafkaload/version.go
