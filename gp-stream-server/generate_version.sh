#!/bin/sh
echo "package version" > ./version/version.go
echo "" >> ./version/version.go
echo "const VERSION=\"$(./getversion)\"">> ./version/version.go
