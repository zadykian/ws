"""Trial of #1930 alone: prefix each line of stdin with the epoch time it arrived."""

import sys
import time

for line in sys.stdin.buffer:
    sys.stdout.write("%.3f " % time.time())
    sys.stdout.flush()
    sys.stdout.buffer.write(line)
    sys.stdout.buffer.flush()
