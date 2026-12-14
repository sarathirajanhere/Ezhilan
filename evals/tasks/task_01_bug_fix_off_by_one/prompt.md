Fix the off-by-one bug in SumInts so that it sums all elements of the slice, including the last one.

The function currently iterates `i < len(nums)-1`, which skips the final element. Change it to `i < len(nums)` so every element is included.

Run `./check.sh` to verify your fix passes all tests.