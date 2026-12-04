#!/usr/bin/env python3
"""Collect shortcuts (.shortcut files, and .wflow files from Workflow, the
app that became Shortcuts) from public GitHub repositories, for
check_shortcuts.py.

Usage (needs the gh tool, logged in):

    python3 tools/corpus/collect_shortcuts.py DIR

GitHub's code search finds the shortcuts that are text, XML property lists,
but not signed or binary ones, which it doesn't index. So this runs two
passes. The first searches code, one query a minute, as
collect_workflows.py does. The second lists the files of every repository
that the first found, and of repositories with a shortcuts topic, and
downloads each .shortcut and .wflow file in them, up to 300 a repository
and 5 MB a file. A .wflow file is kept only if it isn't an Automator
workflow.

It writes DIR/files/<sha>.<ext>, named by the file's Git blob hash, and
DIR/index.jsonl, the repository and path of each file, and picks up where it
left off when run again.
"""
import json, os, subprocess, sys, time, urllib.request, urllib.parse

D = sys.argv[1]
os.makedirs(os.path.join(D, 'files'), exist_ok=True)
idx = os.path.join(D, 'index.jsonl')
seen, repos_done = set(), set()
if os.path.exists(idx):
    for l in open(idx):
        e = json.loads(l)
        if 'sha' in e:
            seen.add(e['sha'])
        if 'repo_done' in e:
            repos_done.add(e['repo_done'])
out = open(idx, 'a')


def log(**e):
    out.write(json.dumps(e) + '\n')
    out.flush()


def gh(*args):
    for attempt in range(6):
        r = subprocess.run(['gh'] + list(args), capture_output=True, text=True)
        if r.returncode == 0:
            return json.loads(r.stdout or 'null')
        if 'rate limit' in r.stderr.lower() or 'secondary' in r.stderr.lower():
            time.sleep(61)
            continue
        return None
    return None


def wanted(path):
    p = path.lower()
    return p.endswith('.shortcut') or p.endswith('.wflow') and not p.endswith('document.wflow')


def fetch(repo, path, sha):
    if sha in seen:
        return False
    url = 'https://raw.githubusercontent.com/' + repo + '/HEAD/' + urllib.parse.quote(path)
    try:
        data = urllib.request.urlopen(url, timeout=30).read()
    except Exception:
        return False
    if path.lower().endswith('.wflow') and (b'AMApplicationBuild' in data[:2048] or b'workflowMetaData' in data):
        return False  # an Automator workflow
    ext = 'wflow' if path.lower().endswith('.wflow') else 'shortcut'
    open(os.path.join(D, 'files', sha + '.' + ext), 'wb').write(data)
    seen.add(sha)
    log(sha=sha, repo=repo, path=path)
    return True


# Pass 1: code search.
terms = ['', 'WFWorkflowActions', 'WFWorkflowActionIdentifier', 'is.workflow.actions', 'runshellscript', 'runapplescript',
         'runjavascriptforautomation', 'WFWorkflowIcon', 'WFWorkflowClientVersion', 'WFTextTokenString', 'gettext',
         'conditional', 'downloadurl', 'setvariable', 'dictionary', 'choosefrommenu', 'WFWorkflowImportQuestions',
         'notification', 'url', 'alert', 'repeat']
repos = set()
for ext in ['shortcut', 'wflow']:
    for t in terms:
        time.sleep(61)
        hits = gh('search', 'code', '--extension', ext, '--limit', '1000', '--json', 'repository,path,sha', *([t] if t else [])) or []
        new = 0
        for h in hits:
            repo = h['repository']['nameWithOwner']
            repos.add(repo)
            if wanted(h['path']) and fetch(repo, h['path'], h['sha']):
                new += 1
        print(f'{ext} {t!r}: {len(hits)} hits, {new} new, {len(seen)} total', flush=True)

# Pass 2: the trees of those repositories, and of repositories by topic.
for topic in ['shortcuts', 'siri-shortcuts', 'ios-shortcuts', 'apple-shortcuts', 'shortcuts-app', 'macos-shortcuts']:
    found = gh('search', 'repos', '--topic', topic, '--limit', '1000', '--json', 'fullName') or []
    repos.update(r['fullName'] for r in found)
    print(f'topic {topic}: {len(found)} repositories', flush=True)
for repo in sorted(repos - repos_done):
    tree = gh('api', f'repos/{repo}/git/trees/HEAD?recursive=1') or {}
    new = 0
    files = [e for e in tree.get('tree') or [] if e.get('type') == 'blob' and wanted(e['path']) and e.get('size', 0) < 5 << 20]
    for e in files[:300]:
        if fetch(repo, e['path'], e['sha']):
            new += 1
    log(repo_done=repo)
    if new:
        print(f'{repo}: {new} new, {len(seen)} total', flush=True)
print(f'done: {len(seen)} files', flush=True)
