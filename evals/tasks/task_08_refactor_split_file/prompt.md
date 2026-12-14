Refactor the monolithic calculator.go file into two files:

1. Keep `calculator.go` with only the `Calculator` type and its `Add`, `Subtract`, `Multiply`, `Divide` methods.
2. Create a new file `ops.go` with the `String` method and any helper functions.

The tests in calculator_test.go must continue to pass after the refactor.

Run `./check.sh` to verify your refactor.