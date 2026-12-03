#!/usr/bin/env python3
"""Compare scriptview with the osadecompile output that versions.py saved for
each version of macOS. Needs no virtual machine, and runs on any system.

Usage:

    go build -o /tmp/sv ./cmd/scriptview
    SCRIPTVIEW=/tmp/sv python3 tools/corpus/compare_versions.py CORPUS [VERSION ...]

CORPUS is the folder that collect_scripts.py made. VERSION is a folder in
CORPUS/versions, such as sonoma; without one, every folder there is compared.
scriptview runs with --macos and the folder's version. The outputs are
compared after dropping trailing whitespace, on each line and at the end, and
spaces after { and [, which the file doesn't record. Blank lines count.

For each version it prints the number of scripts that match, and the most
common differences: the first line that differs, from osadecompile and from
scriptview. TOP sets how many (default 5). SHOW=1 lists every script that
differs, by the key of its saved output, CORPUS/versions/VERSION/decompile/KEY.txt.
"""
import collections, difflib, hashlib, os, re, subprocess, sys
from concurrent.futures import ThreadPoolExecutor

# The major version of each folder that versions.py and osacapture write.
VERSIONS = {'monterey': 12, 'ventura': 13, 'sonoma': 14, 'sequoia': 15, 'tahoe': 26, 'macos27': 27}

SV = os.environ.get('SCRIPTVIEW', 'scriptview')


def norm(s):
    s = re.sub(r'([{\[]) +', r'\1', s)
    return [l.rstrip() for l in s.rstrip().split('\n')]


def scripts(corpus):
    """Yields (path, key) for each compiled script in the corpus list."""
    lst = os.path.join(corpus, 'list-clean.txt')
    if not os.path.exists(lst):
        lst = os.path.join(corpus, 'list.txt')
    for line in open(lst):
        path = line.strip()
        try:
            data = open(path, 'rb').read()
        except OSError:
            continue
        if data.startswith(b'FasdUAS'):
            yield path, hashlib.sha256(data).hexdigest()[:16]


def compare(corpus, folder, files):
    saved = os.path.join(corpus, 'versions', folder, 'decompile')
    version = str(VERSIONS[folder])

    def one(item):
        path, key = item
        p = os.path.join(saved, key + '.txt')
        if not os.path.exists(p):
            return None
        want = norm(open(p, encoding='utf-8', errors='replace').read())
        out = subprocess.run([SV, '--macos', version, path], capture_output=True, timeout=120)
        got = norm(out.stdout.decode('utf-8', 'replace'))
        if want == got:
            return ('match', None)
        for op, i1, i2, j1, j2 in difflib.SequenceMatcher(None, want, got, autojunk=False).get_opcodes():
            if op != 'equal':
                return ('differ', (key, want[i1].strip() if i1 < i2 else '', got[j1].strip() if j1 < j2 else ''))
        return ('differ', (key, '', ''))

    with ThreadPoolExecutor(8) as pool:
        results = [r for r in pool.map(one, files) if r]
    differ = [r[1] for r in results if r[0] == 'differ']
    print(f'== {folder} (macOS {version}): {len(results) - len(differ)} match, {len(differ)} differ')
    # Group by the first differing lines, with string contents elided.
    short = lambda s: re.sub(r'"[^"]*"', '"…"', s)[:60]
    common = collections.Counter((short(a), short(b)) for _, a, b in differ)
    for (a, b), n in common.most_common(int(os.environ.get('TOP', '5'))):
        print(f'  {n:5}  osadecompile: {a}\n         scriptview:   {b}')
    if os.environ.get('SHOW'):
        for key, a, b in differ:
            print(f'  {key}  {a[:80]}  |  {b[:80]}')


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    corpus = sys.argv[1]
    folders = sys.argv[2:] or [v for v in VERSIONS if os.path.isdir(os.path.join(corpus, 'versions', v, 'decompile'))]
    files = list(scripts(corpus))
    for folder in folders:
        if folder not in VERSIONS:
            sys.exit(f'unknown version folder {folder}; known: {", ".join(VERSIONS)}')
        compare(corpus, folder, files)


main()
