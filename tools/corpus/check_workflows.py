#!/usr/bin/env python3
"""Check scriptview's listings of Automator workflows against a second,
separate reading of each document.wflow with Python's plistlib.

Usage:

    go build -o /tmp/sv ./cmd/scriptview
    python3 tools/corpus/check_workflows.py /tmp/sv DIR

DIR is a folder that collect_workflows.py filled. For each workflow, this
builds the listing that scriptview should print, with each action's
settings and the workflow's variables, and compares it with what
scriptview prints. It counts the files that aren't workflows and the ones
that plistlib can't read, and lists the first files that differ.
"""
import datetime, decimal, plistlib, os, sys, subprocess, collections, re
def unhide(v):
    if isinstance(v, str): return ''.join(chr(ord(c) - 0xF0000) if 0xF0000 <= ord(c) < 0xF0020 else c for c in v)
    if isinstance(v, dict): return {k: unhide(x) for k, x in v.items()}
    if isinstance(v, list): return [unhide(x) for x in v]
    return v
sv, D = sys.argv[1], sys.argv[2]
KINDS = {'workflow': 'Workflow', 'application': 'Application', 'servicesmenu': 'Quick Action', 'quickaction': 'Quick Action',
         'folderaction': 'Folder Action', 'printplugin': 'Print Plugin', 'imagecaptureplugin': 'Image Capture Plugin', 'imagecapture': 'Image Capture Plugin',
         'calendaralarm': 'Calendar Alarm', 'icalalarm': 'Calendar Alarm', 'dictation': 'Dictation Command'}
VARKINDS = {'AppleScript': 'AppleScript', 'ShellScript': 'Shell Script', 'CurrentDate': 'Current Date', 'CurrentTime': 'Current Time',
            'CurrentDay': 'Current Day', 'CurrentMonth': 'Current Month', 'CurrentYear': 'Current Year', 'HomeFolder': 'Home Folder'}
def varkind(ident):
    last = ident.rsplit('.', 1)[-1]
    return VARKINDS.get(last) or re.sub(r'(?<!^)(?=[A-Z])', ' ', last) or 'Variable'
def gofloat(f):
    # Go's strconv.FormatFloat(f, 'g', -1, 64): the shortest digits that
    # read back as f, which repr finds too, with an exponent when it's below
    # -4 or from 6.
    if f != f or f in (float('inf'), float('-inf')): return {True: 'NaN'}.get(f != f) or ('+Inf' if f > 0 else '-Inf')
    if f == 0: return '-0' if str(f).startswith('-') else '0'
    sign, digits, exp = decimal.Decimal(repr(f)).as_tuple()
    digits = ''.join(map(str, digits)).rstrip('0') or '0'
    e = exp + len(''.join(map(str, decimal.Decimal(repr(f)).as_tuple().digits))) - 1  # the decimal exponent
    s = '-' if sign else ''
    if e < -4 or e >= 6:
        m = digits[0] + ('.' + digits[1:] if len(digits) > 1 else '')
        return f'{s}{m}e{"+" if e >= 0 else "-"}{abs(e):02d}'
    if e >= len(digits) - 1: return s + digits + '0' * (e - len(digits) + 1)
    if e >= 0: return s + digits[:e + 1] + '.' + digits[e + 1:]
    return s + '0.' + '0' * (-e - 1) + digits
def setting(out, indent, key, v, names):
    prefix = indent + (key + ': ' if key else '')
    if v is None: return
    if isinstance(v, bool): out.append(prefix + ('true' if v else 'false'))
    elif isinstance(v, int): out.append(prefix + str(v))
    elif isinstance(v, float): out.append(prefix + gofloat(v))
    elif isinstance(v, bytes): out.append(f'{prefix}({len(v)} bytes of data)')
    elif isinstance(v, datetime.datetime): out.append(prefix + v.strftime('%Y-%m-%dT%H:%M:%SZ'))
    elif isinstance(v, str):
        if v == '' and key: return
        lines = subst(v, names).replace('\r\n', '\n').split('\n')
        out.append((prefix + lines[0]).rstrip(' '))
        out.extend((indent + '  ' + l).rstrip(' ') for l in lines[1:])
    elif isinstance(v, list):
        if not v: return
        out.append(prefix.rstrip(' '))
        for x in v: setting(out, indent + '  ', '', x, names)
    elif isinstance(v, dict):
        if not v: return
        out.append(prefix.rstrip(' '))
        for k in sorted(v): setting(out, indent + '  ', k, v[k], names)
    else: out.append(prefix + str(v))
def subst(s, names):
    if s in names: return names[s]
    return re.sub(r'\$\(([^)]*)\)', lambda m: '$(' + names[m.group(1)] + ')' if m.group(1) in names else m.group(), s)
def expected(p):
    t = (p.get('workflowMetaData') or {}).get('workflowTypeIdentifier') or ''
    kind = KINDS.get(t.lower().removeprefix('com.apple.automator.'), 'Workflow') if t.lower().startswith('com.apple.automator.') else 'Workflow'
    out = [f'-- Automator {kind}', '']
    variables = [v for v in p.get('variables') or [] if isinstance(v, dict) and isinstance(v.get('UUID'), str) and v['UUID']]
    names = {}
    for v in variables:
        n = v.get('name') if isinstance(v.get('name'), str) else ''
        names[v['UUID']] = n or varkind(v.get('identifier') if isinstance(v.get('identifier'), str) else '')
    blocks = []  # (heading, settings lines, script)
    for v in variables:
        ident = v.get('identifier') if isinstance(v.get('identifier'), str) else ''
        val = v.get('value'); script, detail = '', ''
        if ident.endswith('.Variable.AppleScript'): script = val if isinstance(val, str) else ''
        elif ident.endswith('.Variable.ShellScript'):
            sh, _, script = (val if isinstance(val, str) else '').partition('\n')
            if sh: detail = ', shell: ' + sh
        name = names[v['UUID']]
        head = '-- Variable "%s" (%s%s)' % (name.replace('\\', '\\\\').replace('"', '\\"'), varkind(ident), detail)
        if not script:
            text = val if isinstance(val, str) else ''.join(str(x) for x in val) if isinstance(val, list) else ''
            if text: head += ': ' + subst(text, names)
        blocks.append((head, [], script))
    emit(out, blocks)
    if variables: out.append('')
    blocks = []
    for i, item in enumerate(p.get('actions') or []):
        a = item.get('action') if isinstance(item, dict) else None
        a = a if isinstance(a, dict) else {}
        bid = a.get('BundleIdentifier', ''); prm = a.get('ActionParameters') or {}
        if not isinstance(prm, dict): prm = {}
        script, parts = '', []
        isscript = isinstance(prm.get('COMMAND_STRING'), str) or bid in ('com.apple.Automator.RunScript', 'com.apple.Automator.RunJavaScript')
        if bid in ('com.apple.Automator.RunScript', 'com.apple.Automator.RunJavaScript'):
            script = prm.get('source') or ''
        elif isinstance(prm.get('COMMAND_STRING'), str):
            script = prm.get('COMMAND_STRING') or ''
            if prm.get('shell'): parts.append('shell: ' + prm['shell'])
            m = prm.get('inputMethod')
            if type(m) is int and m in (0, 1): parts.append('pass input: ' + ('to stdin', 'as arguments')[m])
        for k, label in (('IgnoresInput', 'ignores input'), ('ShowWhenRun', 'shows when run'), ('Disabled', 'disabled')):
            if a.get(k) is True: parts.append(label)
        detail = ' (' + ', '.join(parts) + ')' if parts else ''
        lines = []
        if not isscript:
            for k in sorted(prm):
                key = 'variable' if k == 'variableUUID' and isinstance(prm[k], str) and prm[k] in names else k
                setting(lines, '--    ', key, prm[k], names)
        blocks.append((f'-- {i+1}. {a.get("ActionName") or bid or "(unnamed action)"}{detail}', lines, script if isinstance(script, str) else ''))
    emit(out, blocks)
    return '\n'.join(out) + '\n'
def emit(out, blocks):
    prev = False
    for i, (head, lines, script) in enumerate(blocks):
        script = script.replace('\r\n', '\n').rstrip('\n')
        body = bool(lines or script)
        if i > 0 and (prev or body): out.append('')
        out.append(head); out.extend(lines)
        if script: out.append(script)
        prev = body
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
