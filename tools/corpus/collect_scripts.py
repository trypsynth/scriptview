#!/usr/bin/env python3
"""Collect AppleScript files from public GitHub repositories, for compare.py
and roundtrip.py (macOS only, for the compile step).

Usage (needs the gh tool, logged in):

    python3 tools/corpus/collect_scripts.py DIR [--skip owner/repo ...]

1. Lists the repositories that GitHub gives as AppleScript, with one search
   for each year of creation, since a search returns at most 1,000 results.
2. Lists each repository's files with the git trees API, and downloads every
   .scpt and .applescript file from raw.githubusercontent.com.
3. Compiles each .applescript file with osacompile.
4. Writes DIR/list.txt: one path for each distinct file, by content, for the
   .scpt files and the compiled sources.

It writes DIR/repos.jsonl, DIR/files/<owner>/<repo>/<path>, DIR/compiled and
DIR/list.txt, and picks up where it left off when run again. Compiling a
script loads the dictionaries of the apps that it names, which can launch
them, and macOS asks before a script can talk to System Events.
"""
import hashlib, json, os, subprocess, sys, time, urllib.parse, urllib.request
from concurrent.futures import ThreadPoolExecutor

D = sys.argv[1]
skip = set(sys.argv[sys.argv.index('--skip') + 1:]) if '--skip' in sys.argv else set()
FILES, COMPILED = os.path.join(D, 'files'), os.path.join(D, 'compiled')
os.makedirs(FILES, exist_ok=True)
os.makedirs(COMPILED, exist_ok=True)


def gh(*args):
    for attempt in range(5):
        r = subprocess.run(['gh', 'api', '-X', 'GET'] + list(args), capture_output=True, text=True)
        if r.returncode == 0:
            return json.loads(r.stdout)
        if 'rate limit' in r.stderr.lower():
            time.sleep(60)
        elif '404' in r.stderr or '409' in r.stderr:
            return None
        else:
            time.sleep(5)
    return None


# 1. Repositories.
repos_path = os.path.join(D, 'repos.jsonl')
if not os.path.exists(repos_path):
    repos = {}
    for y in range(2008, time.gmtime().tm_year + 1):
        for page in range(1, 11):
            res = gh('search/repositories', '-f', f'q=language:AppleScript created:{y}-01-01..{y}-12-31',
                     '-f', 'per_page=100', '-f', f'page={page}')
            items = (res or {}).get('items', [])
            for it in items:
                repos[it['full_name']] = it['default_branch']
            time.sleep(2.5)
            if len(items) < 100:
                break
        print(f'{y}: {len(repos)} repositories', flush=True)
    with open(repos_path + '.tmp', 'w') as f:
        for name, branch in sorted(repos.items()):
            f.write(json.dumps({'repo': name, 'branch': branch}) + '\n')
    os.rename(repos_path + '.tmp', repos_path)
repos = [json.loads(l) for l in open(repos_path)]
repos = [r for r in repos if r['repo'] not in skip]
print(f'{len(repos)} repositories', flush=True)


# 2. Files.
def fetch(r):
    name, branch = r['repo'], r['branch']
    done = os.path.join(FILES, name, '.done')
    if os.path.exists(done):
        return 0
    tree = gh(f'repos/{name}/git/trees/{urllib.parse.quote(branch, safe="")}', '-f', 'recursive=1')
    n = 0
    for e in (tree or {}).get('tree', []):
        p = e['path']
        if e['type'] != 'blob' or not p.lower().endswith(('.scpt', '.applescript')) or '..' in p.split('/'):
            continue
        dst = os.path.join(FILES, name, p)
        if os.path.exists(dst):
            continue
        url = f'https://raw.githubusercontent.com/{name}/{urllib.parse.quote(branch)}/{urllib.parse.quote(p)}'
        try:
            data = urllib.request.urlopen(url, timeout=60).read()
        except Exception:
            continue
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        open(dst, 'wb').write(data)
        n += 1
    os.makedirs(os.path.dirname(done), exist_ok=True)
    open(done, 'w').close()
    return n


with ThreadPoolExecutor(8) as ex:
    for i, n in enumerate(ex.map(fetch, repos), 1):
        if i % 200 == 0:
            print(f'fetched {i}/{len(repos)}', flush=True)


# 3. Compile the sources, one compiled file for each distinct source.
def walk(ext):
    for r in repos:
        base = os.path.join(FILES, r['repo'])
        for root, _, names in os.walk(base):
            for n in names:
                if n.lower().endswith(ext):
                    yield os.path.join(root, n)


def compile_one(src):
    h = hashlib.sha256(open(src, 'rb').read()).hexdigest()[:16]
    dst = os.path.join(COMPILED, h + '.scpt')
    if os.path.exists(dst) or os.path.exists(dst + '.err'):
        return
    try:
        c = subprocess.run(['osacompile', '-o', dst, src], capture_output=True, timeout=60, stdin=subprocess.DEVNULL)
        if c.returncode:
            open(dst + '.err', 'wb').write(src.encode() + b'\n' + c.stderr)
    except subprocess.TimeoutExpired:
        open(dst + '.err', 'w').write(src + '\ntimeout\n')


sources = list(walk('.applescript'))
print(f'compiling {len(sources)} sources', flush=True)
with ThreadPoolExecutor(4) as ex:
    list(ex.map(compile_one, sources))

# 4. The list of distinct files.
seen, out = set(), []
for f in sorted(walk('.scpt')) + sorted(os.path.join(COMPILED, n) for n in os.listdir(COMPILED) if n.endswith('.scpt')):
    h = hashlib.sha256(open(f, 'rb').read()).digest()
    if h not in seen:
        seen.add(h)
        out.append(f)
open(os.path.join(D, 'list.txt'), 'w').write('\n'.join(out) + '\n')
print(f'{len(out)} distinct files in list.txt', flush=True)
