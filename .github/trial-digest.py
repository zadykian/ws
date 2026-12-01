"""Trial of #1930 alone: a digest of the traces that trial-trace.sh wrote.

trial-digest.py DIR MODE prints, for each DIR/*.strace of MODE, the processes that ran 0.1 s or
more as a tree in start order, the time by program, and the silences where no process started or
ended. Then the per-unit plan times of ws's own, from DIR/timings.txt and DIR/guest-timings.txt.
"""

import collections
import glob
import os
import re
import sys

LINE = re.compile(r"^(\d+)\s+(\d+\.\d+)\s+(.*)$")
EXEC = re.compile(r'^execve\("((?:[^"\\]|\\.)*)", \[(.*)')
RESUMED_EXEC = re.compile(r"^<\.\.\. execve resumed>.*= (-?\d+)")
CLONE = re.compile(r"^(?:<\.\.\. )?(clone3?|vfork|fork)\b.*= (\d+)\s*$")
EXITED = re.compile(r"^\+\+\+ (?:exited with (\d+)|killed by (\S+))")
STR = re.compile(r'"((?:[^"\\]|\\.)*)"(\.\.\.)?')


def argv_of(rest):
    """The argv strings of the text after execve's '['."""
    args = []
    i = 0
    while i < len(rest):
        if rest[i] == "]":
            break
        m = STR.match(rest, i)
        if m:
            args.append(m.group(1) + ("..." if m.group(2) else ""))
            i = m.end()
        else:
            i += 1
    return args


class Proc:
    def __init__(self, pid, start, argv):
        self.pid, self.start, self.argv = pid, start, argv
        self.end = None
        self.status = None
        self.parent = None
        self.depth = 0

    def name(self):
        return os.path.basename(self.argv[0]) if self.argv else "?"

    def line(self, width=150):
        text = " ".join(self.argv)
        return text if len(text) <= width else text[: width - 3] + "..."


def parse(path):
    procs, open_by_pid, by_pid = [], {}, collections.defaultdict(list)
    parent_of, pending, last = {}, {}, 0.0
    with open(path, errors="replace") as f:
        for raw in f:
            m = LINE.match(raw.rstrip("\n"))
            if not m:
                continue
            pid, t, body = int(m.group(1)), float(m.group(2)), m.group(3)
            last = max(last, t)
            e = EXEC.match(body)
            if e:
                if body.endswith("<unfinished ...>"):
                    pending[pid] = (t, argv_of(e.group(2)))
                    continue
                if not re.search(r"= 0\s*$", body):
                    continue
                start(procs, open_by_pid, by_pid, pid, t, argv_of(e.group(2)))
                continue
            r = RESUMED_EXEC.match(body)
            if r:
                if pid in pending and r.group(1) == "0":
                    t0, argv = pending.pop(pid)
                    start(procs, open_by_pid, by_pid, pid, t0, argv)
                else:
                    pending.pop(pid, None)
                continue
            c = CLONE.match(body)
            if c:
                parent_of[int(c.group(2))] = pid
                continue
            x = EXITED.match(body)
            if x and pid in open_by_pid:
                p = open_by_pid.pop(pid)
                p.end = t
                p.status = x.group(1) or x.group(2)
    for p in open_by_pid.values():
        p.end = last
    for p in procs:
        q = parent_of.get(p.pid)
        seen = set()
        while q is not None and q not in seen:
            seen.add(q)
            cands = [r for r in by_pid.get(q, []) if r.start <= p.start and r is not p]
            if cands:
                p.parent = cands[-1]
                break
            q = parent_of.get(q)
        if p.parent is None:
            same = [r for r in by_pid[p.pid] if r.start < p.start]
            if same:
                p.parent = same[-1].parent
        p.depth = p.parent.depth + 1 if p.parent else 0
    return procs, last


def start(procs, open_by_pid, by_pid, pid, t, argv):
    if pid in open_by_pid:
        open_by_pid[pid].end = t
    p = Proc(pid, t, argv)
    procs.append(p)
    open_by_pid[pid] = p
    by_pid[pid].append(p)


def stages(log):
    """The epoch times of mise's stages, from the stamped output."""
    marks = []
    if not os.path.exists(log):
        return marks
    with open(log, errors="replace") as f:
        lines = f.readlines()
    for i, line in enumerate(lines):
        parts = line.split(" ", 1)
        if len(parts) < 2:
            continue
        if "bootstrap: " in parts[1] or re.search(r"package\(s\) already installed|^ws ubuntu", parts[1]):
            marks.append((float(parts[0]), parts[1].strip()[:110]))
    return marks


def digest(path, threshold=0.1):
    procs, last = parse(path)
    name = os.path.basename(path)[: -len(".strace")]
    if not procs:
        print(f"== {name}: no process in the trace")
        return
    t0 = procs[0].start
    print(f"\n== {name}: {last - t0:.2f} s traced, {len(procs)} execs")
    for t, text in stages(os.path.join(os.path.dirname(path), name + ".log")):
        print(f"   stage +{t - t0:7.2f}  {text}")
    print(f"-- processes of {threshold} s or more, in start order: +start duration argv")
    for p in procs:
        d = p.end - p.start
        if d >= threshold:
            print(f"   +{p.start - t0:7.2f} {d:7.2f} {'  ' * min(p.depth, 12)}{p.line()}")
    print("-- by program: count, inclusive seconds")
    agg = collections.defaultdict(lambda: [0, 0.0])
    for p in procs:
        key = p.name()
        if key in ("ws", "mise", "incus", "sh", "bash") and len(p.argv) > 1:
            key += " " + " ".join(a for a in p.argv[1:4] if not a.startswith("/"))
        agg[key][0] += 1
        agg[key][1] += p.end - p.start
    for key, (n, s) in sorted(agg.items(), key=lambda kv: -kv[1][1])[:30]:
        print(f"   {n:5d} {s:8.2f}  {key[:110]}")
    print("-- silences of 0.4 s or more: +from length, the innermost process running")
    events = sorted({p.start for p in procs} | {p.end for p in procs})
    for a, b in zip(events, events[1:]):
        if b - a >= 0.4:
            running = [p for p in procs if p.start <= a and p.end >= b]
            inner = max(running, key=lambda p: (p.depth, p.start)) if running else None
            print(f"   +{a - t0:7.2f} {b - a:6.2f}  {inner.line(110) if inner else '-'}")


def timings(path):
    if not os.path.exists(path):
        return
    print(f"\n== ws's own plan times, {os.path.basename(path)}: per process, total and top steps")
    runs = collections.defaultdict(list)
    with open(path) as f:
        for line in f:
            parts = line.split()
            if len(parts) >= 4:
                runs[parts[1]].append((parts[2], float(parts[3])))
    for pid, steps in runs.items():
        total = sum(s for _, s in steps)
        top = sorted(steps, key=lambda kv: -kv[1])[:8]
        print(f"   pid {pid}: {len(steps)} steps, {total:.2f} s; " + ", ".join(f"{n} {s:.2f}" for n, s in top))


def main():
    out, mode = sys.argv[1], sys.argv[2]
    prefixes = ("host-", "guest-") if mode == "plain" else ("task-",)
    for path in sorted(glob.glob(os.path.join(out, "*.strace"))):
        if os.path.basename(path).startswith(prefixes):
            digest(path)
    if mode == "plain":
        timings(os.path.join(out, "timings.txt"))
        timings(os.path.join(out, "guest-timings.txt"))
    else:
        timings(os.path.join(out, "timings.txt"))
    runs = os.path.join(out, "runs.txt")
    if os.path.exists(runs):
        print("\n== runs")
        with open(runs) as f:
            for line in f:
                print("   " + line.rstrip()[:220])


main()
