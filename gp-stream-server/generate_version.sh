#!/bin/sh
echo "package main" > ./version.go
echo "" >> ./version.go
echo "const VERSION=\"$(./getversion)\"">> ./version.go
