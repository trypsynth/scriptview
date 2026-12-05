#!/usr/bin/env python3
"""Run scriptview on every file of a corpus, and report the files that fail.

Usage:

    go build -o /tmp/sv ./cmd/scriptview
    SCRIPTVIEW=/tmp/sv python3 tools/corpus/sweep.py FOLDER [COMMAND]

FOLDER is a corpus folder, such as ~/scriptview-corpus/classic/stacks/files.
COMMAND is a scriptview command, such as text; without one, scriptview prints
each file's scripts. Each file must print in under 15 seconds (LIMIT sets
another), with exit status 0. The files run 8 at a time (JOBS sets another).
The script prints the number of files, the time the sweep took, and each file
that failed, timed out, or took over a second, with what it printed on stderr.
"""
import os, subprocess, sys, time
from concurrent.futures import ThreadPoolExecutor

SV = os.environ.get('SCRIPTVIEW', 'scriptview')
LIMIT = float(os.environ.get('LIMIT', 15))
JOBS = int(os.environ.get('JOBS', 8))


def run(path, command):
    args = [SV] + ([command] if command else []) + [path]
    start = time.time()
    try:
        p = subprocess.run(args, capture_output=True, timeout=LIMIT, stdin=subprocess.DEVNULL)
    except subprocess.TimeoutExpired:
        return path, 'timeout', LIMIT, ''
    took = time.time() - start
    if p.returncode:
        return path, f'exit {p.returncode}', took, p.stderr.decode('utf-8', 'replace').strip()[:200]
    return path, 'ok', took, ''


def main():
    folder = sys.argv[1]
    command = sys.argv[2] if len(sys.argv) > 2 else None
    paths = sorted(os.path.join(folder, n) for n in os.listdir(folder))
    start = time.time()
    with ThreadPoolExecutor(JOBS) as ex:
        results = list(ex.map(lambda p: run(p, command), paths))
    took = time.time() - start
    bad = [r for r in results if r[1] != 'ok']
    slow = sorted((r for r in results if r[1] == 'ok' and r[2] > 1), key=lambda r: -r[2])
    print(f'{len(paths)} files in {took:.0f} s: {len(paths) - len(bad)} ok, {len(bad)} failed')
    for path, status, t, err in bad:
        print(f'  {status}: {path} {err}')
    for path, _, t, _ in slow[:10]:
        print(f'  slow, {t:.1f} s: {path}')


if __name__ == '__main__':
    main()
