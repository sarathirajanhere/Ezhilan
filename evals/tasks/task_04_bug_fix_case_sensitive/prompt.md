Fix the case-sensitive comparison in IsAdmin. The function should treat "admin", "ADMIN", "Admin", and any other case variation as true.

Use strings.EqualFold(username, "admin") instead of username == "admin".

Run `./check.sh` to verify your fix passes all tests.