#!/usr/bin/env python3
"""Collect Automator workflows (document.wflow files) from public GitHub
repositories, for check_workflows.py.

Usage (needs the gh tool, logged in):

    python3 tools/corpus/collect_workflows.py DIR

GitHub's code search returns at most 1,000 results for each query and
allows 10 requests a minute, so this runs one query a minute, each with an
extra word, and downloads each new file from raw.githubusercontent.com.
It writes DIR/files/<sha>.wflow and DIR/index.jsonl, the repository and
path of each file, and picks up where it left off when run again.
"""
import json, os, subprocess, sys, time, urllib.request, urllib.parse
D = sys.argv[1]
os.makedirs(os.path.join(D, 'files'), exist_ok=True)
idx = os.path.join(D, 'index.jsonl')
seen = set()
if os.path.exists(idx):
    for l in open(idx):
        seen.add(json.loads(l)['sha'])
terms = ['', 'RunScript', 'RunShellScript', 'RunJavaScript', 'com.apple.Automator', 'AppleScript', 'osascript',
         'source', 'COMMAND_STRING', 'servicesMenu', 'application', 'Finder', 'tell', 'python', 'Safari', 'Mail',
         'clipboard', 'folder', 'file', 'text', 'image', 'run', 'input', 'return', 'display', 'dialog', 'set', 'end',
         'Music', 'iTunes', 'Terminal', 'Photos', 'PDF', 'Calendar', 'Notes', 'Keynote', 'Pages', 'Numbers',
         'workflowTypeIdentifier', 'folderActions', 'applet', 'Quick', 'perl', 'ruby', 'node', 'JavaScript', 'zsh', 'bash']
def search(q):
    for attempt in range(6):
        time.sleep(61)
        r = subprocess.run(['gh', 'search', 'code', '--filename', 'document.wflow', '--limit', '1000', '--json', 'repository,path,sha'] + ([q] if q else []), capture_output=True, text=True)
        if r.returncode == 0:
            return json.loads(r.stdout or '[]')
    return []
out = open(idx, 'a')
for t in terms:
    hits = search(t)
    new = 0
    for h in hits:
        if h['sha'] in seen:
            continue
        repo = h['repository']['nameWithOwner']
        url = 'https://raw.githubusercontent.com/' + repo + '/HEAD/' + urllib.parse.quote(h['path'])
        try:
            data = urllib.request.urlopen(url, timeout=30).read()
        except Exception:
            continue
        open(os.path.join(D, 'files', h['sha'] + '.wflow'), 'wb').write(data)
        seen.add(h['sha']); new += 1
        out.write(json.dumps({'sha': h['sha'], 'repo': repo, 'path': h['path']}) + '\n'); out.flush()
    print(f'{t!r}: {len(hits)} hits, {new} new, {len(seen)} total', flush=True)
    time.sleep(7)
