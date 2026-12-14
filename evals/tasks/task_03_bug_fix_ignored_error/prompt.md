Fix the ignored error in ReadFirstLine. When os.ReadFile fails (e.g., file doesn't exist), the function should return an empty string instead of proceeding with nil data.

Check the error and return "" when it occurs:
- if err != nil, return ""
- otherwise split the data and return the first line

Run `./check.sh` to verify your fix passes all tests.