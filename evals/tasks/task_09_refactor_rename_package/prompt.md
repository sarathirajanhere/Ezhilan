Rename the package `oldpkg` to `newpkg` across all files in the repository:

1. `greeter.go`: change `package oldpkg` to `package newpkg`
2. `farewell.go`: change `package oldpkg` to `package newpkg`
3. `oldpkg_test.go`: change `package oldpkg` to `package newpkg`

All tests must continue to pass after the rename.

Run `./check.sh` to verify your refactor.