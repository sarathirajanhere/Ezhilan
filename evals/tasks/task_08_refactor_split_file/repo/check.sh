#!/bin/bash
cd "$(dirname "$0")"

# Verify structure: Add must be in calculator.go, String in ops.go
if ! grep -q "func (c \*Calculator) Add" calculator.go 2>/dev/null; then
    echo "FAIL: Calculator.Add not in calculator.go"
    exit 1
fi
if ! grep -q "func (c \*Calculator) String" ops.go 2>/dev/null; then
    echo "FAIL: Calculator.String not in ops.go"
    exit 1
fi

go test ./...
