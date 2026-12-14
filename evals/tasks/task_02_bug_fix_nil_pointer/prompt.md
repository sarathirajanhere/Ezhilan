Fix the nil pointer dereference in GetValue. When cfg is nil, the function should return 0 instead of panicking.

Add a nil check at the beginning of GetValue:
- if cfg == nil, return 0
- otherwise return cfg.Value

Run `./check.sh` to verify your fix passes all tests.