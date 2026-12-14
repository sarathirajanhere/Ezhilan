#!/bin/bash
cd "$(dirname "$0")"

# Verify no oldpkg references remain
if grep -rl "oldpkg" *.go 2>/dev/null; then
    echo "FAIL: oldpkg references still present"
    exit 1
fi

# Verify package is newpkg
if ! grep -q "^package newpkg" *.go 2>/dev/null; then
    echo "FAIL: package newpkg not found"
    exit 1
fi

go test ./...
