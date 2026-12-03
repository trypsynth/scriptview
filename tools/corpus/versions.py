#!/usr/bin/env python3
"""Capture osadecompile and osacompile output on several macOS versions, in
virtual machines (Apple silicon only; needs tart).

Usage:

    GOOS=darwin GOARCH=arm64 go build -o CORPUS/osacapture ./tools/corpus/osacapture
    python3 tools/corpus/versions.py CORPUS [VERSION ...]

    GOOS=darwin GOARCH=arm64 go build -o CORPUS/genterms ./tools/genterms
    python3 tools/corpus/versions.py --genterms CORPUS [VERSION ...]

With --genterms, it runs genterms in each VM instead, and writes each
version's terms to CORPUS/versions/<version>/terms.tsv, for genterms -merge.
The images lack Xcode, which /usr/bin/sdef needs, so build sdefdump, which
does the same, into CORPUS first (see its package comment).

CORPUS is the folder that collect_scripts.py made, with list.txt (or
list-clean.txt) and sources.txt, the .applescript files to compile. For each
version, such as sonoma, this clones Cirrus Labs' base image, starts it with
CORPUS shared read-only, runs osacapture in it, and writes the results to
CORPUS/versions/<version>. Then it deletes the VM and the downloaded image,
since each takes 25 GB or more.

Monterey needs steps that this script doesn't take. Its image uses tart's old
disk layout, which tart 2.31 and later can't clone: clone it with tart 2.30.6.
It has no guest agent, so tart exec doesn't reach it, and macOS 12 can't mount
shared folders. Copy the corpus in with scp (user admin, password admin), run
osacapture there, and copy the results back.
"""
import os, subprocess, sys, time

IMAGES = {
    'monterey': 'ghcr.io/cirruslabs/macos-monterey-base:latest',  # 12
    'ventura': 'ghcr.io/cirruslabs/macos-ventura-base:latest',    # 13
    'sonoma': 'ghcr.io/cirruslabs/macos-sonoma-base:latest',      # 14
    'sequoia': 'ghcr.io/cirruslabs/macos-sequoia-base:latest',    # 15
    'tahoe': 'ghcr.io/cirruslabs/macos-tahoe-base:latest',        # 26
}
GUEST = '/Volumes/My Shared Files'

args = sys.argv[1:]
genterms = '--genterms' in args
args = [a for a in args if a != '--genterms']
corpus = os.path.abspath(args[0])
versions = args[1:] or list(IMAGES)
lst = 'list-clean.txt' if os.path.exists(os.path.join(corpus, 'list-clean.txt')) else 'list.txt'


def tart(*args, **kw):
    return subprocess.run(['tart'] + list(args), **kw)


for v in versions:
    out = os.path.join(corpus, 'versions', v)
    os.makedirs(out, exist_ok=True)
    name = 'sv-' + v
    if tart('get', name, capture_output=True).returncode:
        print(f'{v}: cloning', flush=True)
        tart('clone', IMAGES[v], name, check=True)
    tart('set', name, '--cpu', '8', '--memory', '16384')
    vm = subprocess.Popen(['tart', 'run', '--no-graphics', f'--dir=corpus:{corpus}:ro', f'--dir=out:{out}', name],
                          stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        for _ in range(120):
            if tart('exec', name, 'test', '-d', f'{GUEST}/corpus', capture_output=True).returncode == 0:
                break
            time.sleep(5)
        else:
            sys.exit(f'{v}: the VM did not start')
        print(f'{v}: running', flush=True)
        if genterms:
            # /usr/bin/sdef needs Xcode, which the images lack: genterms runs
            # sdefdump instead.
            r = tart('exec', name, 'env', f'SDEF={GUEST}/corpus/sdefdump', f'{GUEST}/corpus/genterms',
                     '-o', f'{GUEST}/out/terms.tsv')
        else:
            r = tart('exec', name, f'{GUEST}/corpus/osacapture', '-list', f'{GUEST}/corpus/{lst}',
                     '-sources', f'{GUEST}/corpus/sources.txt', '-from', corpus, '-to', f'{GUEST}/corpus',
                     '-out', f'{GUEST}/out')
        print(f'{v}: exited {r.returncode}', flush=True)
    finally:
        tart('stop', name)
        vm.wait()
    if r.returncode == 0:
        tart('delete', name)
        tart('delete', IMAGES[v], capture_output=True)
