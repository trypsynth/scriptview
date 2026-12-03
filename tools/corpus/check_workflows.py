#!/usr/bin/env python3
"""Check scriptview's listings of Automator workflows against a second,
separate reading of each document.wflow with Python's plistlib.

Usage:

    go build -o /tmp/sv ./cmd/scriptview
    python3 tools/corpus/check_workflows.py /tmp/sv DIR

DIR is a folder that collect_workflows.py filled. For each workflow, this
builds the listing that scriptview should print and compares it with what
scriptview prints. It counts the files that aren't workflows and the ones
that plistlib can't read, and lists the first files that differ.
"""
import plistlib, os, sys, subprocess, collections, re
def unhide(v):
    if isinstance(v, str): return ''.join(chr(ord(c) - 0xF0000) if 0xF0000 <= ord(c) < 0xF0020 else c for c in v)
    if isinstance(v, dict): return {k: unhide(x) for k, x in v.items()}
    if isinstance(v, list): return [unhide(x) for x in v]
    return v
sv, D = sys.argv[1], sys.argv[2]
KINDS = {'workflow': 'Workflow', 'application': 'Application', 'servicesmenu': 'Quick Action', 'quickaction': 'Quick Action',
         'folderaction': 'Folder Action', 'printplugin': 'Print Plugin', 'imagecaptureplugin': 'Image Capture Plugin', 'imagecapture': 'Image Capture Plugin',
         'calendaralarm': 'Calendar Alarm', 'icalalarm': 'Calendar Alarm', 'dictation': 'Dictation Command'}
def expected(p):
    t = (p.get('workflowMetaData') or {}).get('workflowTypeIdentifier') or ''
    kind = KINDS.get(t.lower().removeprefix('com.apple.automator.'), 'Workflow') if t.lower().startswith('com.apple.automator.') else 'Workflow'
    out = [f'-- Automator {kind}', '']
    prev = False
    for i, item in enumerate(p.get('actions') or []):
        a = item.get('action') if isinstance(item, dict) else None
        a = a if isinstance(a, dict) else {}
        bid = a.get('BundleIdentifier', ''); prm = a.get('ActionParameters') or {}
        script, detail = '', ''
        if bid in ('com.apple.Automator.RunScript', 'com.apple.Automator.RunJavaScript'):
            script = prm.get('source') or ''
        elif isinstance(prm.get('COMMAND_STRING'), str):
            script = prm.get('COMMAND_STRING') or ''
            parts = []
            if prm.get('shell'): parts.append('shell: ' + prm['shell'])
            m = prm.get('inputMethod')
            if type(m) is int and m in (0, 1): parts.append('pass input: ' + ('to stdin', 'as arguments')[m])
            if parts: detail = ' (' + ', '.join(parts) + ')'
        script = script if isinstance(script, str) else ''
        script = script.replace('\r\n', '\n').rstrip('\n')
        if prev or (script and i > 0): out.append('')
        out.append(f'-- {i+1}. {a.get("ActionName") or bid or "(unnamed action)"}{detail}')
        if script: out.append(script)
        prev = bool(script)
    return '\n'.join(out) + '\n'
res = collections.Counter(); diffs = []
scripts = collections.Counter()
for n in sorted(os.listdir(os.path.join(D, 'files'))):
    f = os.path.join(D, 'files', n); b = open(f, 'rb').read()
    try:
        p = plistlib.loads(b)
    except Exception:
        try:
            p = unhide(plistlib.loads(re.sub(rb'[\x00-\x08\x0b\x0c\x0e-\x1f]', lambda m: ('\\U%08X' % (0xF0000 + m.group()[0])).encode().decode('unicode_escape').encode(), b)))
            res['has control characters'] += 1
        except Exception:
            res['python cannot read'] += 1; continue
    if not isinstance(p, dict) or not ('AMApplicationBuild' in p or 'AMDocumentVersion' in p or 'actions' in p and 'workflowMetaData' in p):
        res['not a workflow'] += 1; continue
    r = subprocess.run([sv, f], capture_output=True, stdin=subprocess.DEVNULL, timeout=30)
    got = r.stdout.decode('utf-8', 'replace'); want = expected(p)
    for line in want.split('\n'):
        if line.startswith('-- ') and '. ' in line and ('Run AppleScript' in line or 'Run Shell Script' in line or 'Run JavaScript' in line): scripts[line.split('. ', 1)[1].split(' (')[0]] += 1
    if got == want: res['match'] += 1
    else: res['differs'] += 1; diffs.append((n, r.stderr.decode()[:100]))
print(dict(res)); print('script actions:', dict(scripts))
for n, e in diffs[:15]: print('DIFF', n, e)
