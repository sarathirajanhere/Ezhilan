Fix the configuration loading system so that LoadConfig actually reads from the given file path and ParseConfig correctly parses the timeout value.

Current issues:
1. `LoadConfig` ignores the `path` argument and returns a hardcoded config. It should read the file at `path`, parse it using `ParseConfig`, and return the result.
2. `ParseConfig` ignores parse errors for the `timeout` field and always sets `c.Timeout = 30`. It should parse the integer value from the string and handle errors properly.

You must read both `config.go` and `parser.go` to understand how they interact before making changes.

Run `./check.sh` to verify your fix passes all tests.