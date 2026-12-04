#!/usr/bin/env python3
"""Check scriptview's listings of shortcuts against a second, separate
reading of each file.

Usage (on a Mac, for compression_tool):

    go build -o /tmp/sv ./cmd/scriptview
    python3 tools/corpus/check_shortcuts.py /tmp/sv DIR

DIR is a folder that collect_shortcuts.py filled. For each shortcut, this
reads the property list with Python's plistlib; for a signed shortcut, it
takes the archive out of its container itself and has compression_tool
decompress it. It builds the listing that scriptview should print, and
compares the two. It counts the files that aren't shortcuts, and lists the
first files that differ.
"""
import collections, datetime, decimal, os, plistlib, re, struct, subprocess, sys

sv, D = sys.argv[1], sys.argv[2]
NAMES = dict(re.findall(r'"([^"]+)":\s+"([^"]+)",', open(os.path.join(os.path.dirname(__file__), '../../internal/shortcuts/names.go')).read()))
FLOW = {'conditional': ('If', 'Otherwise', 'End If'), 'choosefrommenu': ('Choose from Menu', 'Menu Item', 'End Menu'),
        'repeat.count': ('Repeat', '', 'End Repeat'), 'repeat.each': ('Repeat with Each', '', 'End Repeat')}
SCRIPT_KEYS = ['Script', 'WFScriptActionScript', 'WFShellScriptActionScript', 'WFAppleScriptActionScript', 'WFJavaScriptActionScript', 'WFSSHScript']
GIVEN = {'ExtensionInput': 'Shortcut Input', 'Clipboard': 'Clipboard', 'CurrentDate': 'Current Date', 'Ask': 'Ask Each Time',
         'DeviceDetails': 'Device Details', 'Input': 'Input'}
CLASSES = {'WFStringContentItem': 'Text', 'WFNumberContentItem': 'Number', 'WFDictionaryContentItem': 'Dictionary',
           'WFBooleanContentItem': 'Boolean', 'WFDateContentItem': 'Date', 'WFURLContentItem': 'URL', 'WFImageContentItem': 'Image',
           'WFGenericFileContentItem': 'File', 'WFRichTextContentItem': 'Rich Text', 'WFPDFContentItem': 'PDF',
           'WFLocationContentItem': 'Location', 'WFContactContentItem': 'Contact', 'WFEmailAddressContentItem': 'Email Address',
           'WFPhoneNumberContentItem': 'Phone Number', 'WFArticleContentItem': 'Article'}


def unsign(b):
    """The Shortcut.wflow in a signed shortcut (AEA profile 0)."""
    auth = struct.unpack('<I', b[8:12])[0]
    p = 12 + auth + 224
    size, _, seg, per, comp, ck = struct.unpack('<QQIIBB', b[p:p + 26])
    ck = {0: 0, 1: 8, 2: 32}[ck]
    p += 48 + 32
    out = b''
    while len(out) < size:
        heads = [struct.unpack('<II', b[p + i * (8 + ck):p + i * (8 + ck) + 8]) for i in range(per)]
        p += per * (8 + ck) + 32 + per * 32
        for orig, raw in heads:
            if orig == 0:
                break
            data = b[p:p + raw]; p += raw
            if raw != orig:
                data = subprocess.run(['compression_tool', '-decode', '-a', 'lzfse'], input=data, capture_output=True, check=True).stdout
            out += data
    # The Apple Archive: find Shortcut.wflow's DATA blob.
    sizes = {'*': 0, '1': 1, '2': 2, '4': 4, '8': 8, 'T': 12, 'S': 8, 'F': 4, 'G': 20, 'H': 32, 'I': 48, 'J': 64}
    a = out
    while a:
        hsize = struct.unpack('<H', a[4:6])[0]
        h, a = a[6:hsize], a[hsize:]
        typ, pat, blobs = None, None, []
        while h:
            key, sub, h = h[:3], chr(h[3]), h[4:]
            if sub == 'P':
                n = 2 + struct.unpack('<H', h[:2])[0]
            elif sub in 'ABC':
                n = {'A': 2, 'B': 4, 'C': 8}[sub]
            else:
                n = sizes[sub]
            v, h = h[:n], h[n:]
            if key == b'TYP': typ = v
            if key == b'PAT': pat = v[2:].decode()
            if sub in 'ABC': blobs.append((key, int.from_bytes(v, 'little')))
        for key, n in blobs:
            if key == b'DAT' and typ == b'F' and pat == 'Shortcut.wflow':
                return a[:n]
            a = a[n:]
    raise ValueError('no Shortcut.wflow')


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


def att(v):
    t = v.get('Type')
    if t == 'ActionOutput': name = v.get('OutputName') or 'Output'
    elif t == 'Variable': name = v.get('VariableName') or ''
    else: name = GIVEN.get(t) or t or '?'
    for g in v.get('Aggrandizements') or []:
        k = g.get('Type')
        if k == 'WFPropertyVariableAggrandizement': name += '.' + (g.get('PropertyName') or '')
        elif k == 'WFDictionaryValueVariableAggrandizement': name += '[' + (g.get('DictionaryKey') or '') + ']'
        elif k == 'WFCoercionVariableAggrandizement':
            c = g.get('CoercionItemClass') or ''
            name += ' as ' + (CLASSES.get(c) or c.removeprefix('WF').removesuffix('ContentItem') or c)
        elif k == 'WFDateFormatVariableAggrandizement':
            name += ' (date format: ' + (g.get('WFDateFormat') or g.get('WFDateFormatStyle') or '') + ')'
        else: name += f' ({k})'
    return '{' + name + '}'


def is_att(v):
    return isinstance(v, dict) and (v.get('Type') in GIVEN or v.get('Type') in ('Variable', 'ActionOutput'))


def text(v):
    """v as text, or None."""
    if isinstance(v, str): return v
    if not isinstance(v, dict): return None
    inner = v.get('Value') if isinstance(v.get('Value'), dict) else {}
    t = v.get('WFSerializationType')
    if t == 'WFTextTokenString':
        s = inner.get('string') or ''
        u = s.encode('utf-16-le', 'surrogatepass')
        places = []
        for k, a in (inner.get('attachmentsByRange') or {}).items():
            m = re.fullmatch(r'\{(\d+), *(\d+)\}', k)
            if m: places.append((int(m[1]), int(m[2]), att(a)))
        end = len(u) // 2
        for loc, n, txt in sorted(places, reverse=True):
            if loc + n > end: continue
            u = u[:2 * loc] + txt.encode('utf-16-le') + u[2 * (loc + n):]
            end = loc
        return u.decode('utf-16-le', 'replace')  # a range can split a pair; Go makes each half U+FFFD too
    if t == 'WFTextTokenAttachment': return att(inner)
    if t is None:
        if is_att(inner) and len(v) == 1: return att(inner)
        if v.get('Type') == 'Variable' and len(v) == 2: return text(v.get('Variable'))
    return None


def setting(out, indent, key, v):
    prefix = indent + (key + ': ' if key else '')
    s = text(v)
    if s is not None:
        if s == '' and key: return
        lines = s.replace('\r\n', '\n').split('\n')
        out.append((prefix + lines[0]).rstrip(' '))
        out.extend((indent + '  ' + l).rstrip(' ') for l in lines[1:])
    elif v is None: pass
    elif isinstance(v, bool): out.append(prefix + ('true' if v else 'false'))
    elif isinstance(v, int): out.append(prefix + str(v))
    elif isinstance(v, float): out.append(prefix + gofloat(v))
    elif isinstance(v, bytes): out.append(f'{prefix}({len(v)} bytes of data)')
    elif isinstance(v, datetime.datetime): out.append(prefix + v.strftime('%Y-%m-%dT%H:%M:%SZ'))
    elif isinstance(v, list):
        if not v: return
        out.append(prefix.rstrip(' '))
        for x in v: setting(out, indent + '  ', '', x)
    elif isinstance(v, dict):
        inner = v.get('Value') if isinstance(v.get('Value'), dict) else {}
        t = v.get('WFSerializationType')
        if t == 'WFDictionaryFieldValue':
            if 'WFSerializationType' in inner:
                return setting(out, indent, key, inner)
            items = inner.get('WFDictionaryFieldValueItems') or []
            if not items: return
            out.append(prefix.rstrip(' '))
            for it in items:
                it = it if isinstance(it, dict) else {}
                setting(out, indent + '  ', text(it.get('WFKey')) or '""', it.get('WFValue'))
            return
        if t is not None and 'Value' in v:
            return setting(out, indent, key, v['Value'])
        if not v: return
        out.append(prefix.rstrip(' '))
        for k in sorted(v): setting(out, indent + '  ', k, v[k])
    else: out.append(prefix + str(v))


def expected(p):
    out = ['-- Shortcut', '']
    qs = [q for q in p.get('WFWorkflowImportQuestions') or [] if isinstance(q, dict)]
    for q in qs:
        idx = q.get('ActionIndex') if isinstance(q.get('ActionIndex'), int) else -1
        out.append(f'-- Asks when added, for {q.get("ParameterKey") or "a setting"} of action {idx + 1}: {" ".join(str(q.get("Text") or "").split())}')
        if q.get('DefaultValue') is not None: setting(out, '--    ', 'default', q['DefaultValue'])
    if qs: out.append('')
    depth, prev = 0, False
    for i, a in enumerate(p['WFWorkflowActions']):
        a = a if isinstance(a, dict) else {}
        ident = a.get('WFWorkflowActionIdentifier') if isinstance(a.get('WFWorkflowActionIdentifier'), str) else ''
        prm = a.get('WFWorkflowActionParameters')
        prm = dict(prm) if isinstance(prm, dict) else {}
        short = ident.removeprefix('is.workflow.actions.')
        name = NAMES.get(short) or ident or '(unnamed action)'
        level = depth
        if short in FLOW:
            mode = prm.get('WFControlFlowMode') if type(prm.get('WFControlFlowMode')) is int else 0
            labels = FLOW[short]
            if mode == 0: name = labels[0]; depth += 1
            elif mode == 1:
                level -= 1; name = labels[1] or name
                if short == 'choosefrommenu':
                    for k in ('WFMenuItemTitle', 'WFMenuItem'):
                        t = text(prm.get(k))
                        if t is not None:
                            if ' '.join(t.split()): name += ': ' + ' '.join(t.split())
                            break
                    prm.pop('WFMenuItemTitle', None); prm.pop('WFMenuItem', None)
            elif mode == 2: level -= 1; depth = max(depth - 1, 0); name = labels[2]
            level = max(level, 0)
        indent = '  ' * level
        script = ''
        if short.startswith('run') and short.endswith('script') or short == 'runjavascriptforautomation':
            for k in SCRIPT_KEYS:
                if k in prm and text(prm[k]) is not None:
                    script = text(prm.pop(k)).replace('\r\n', '\n').rstrip('\n'); break
        body = []
        for k in sorted(prm):
            if k not in ('UUID', 'GroupingIdentifier', 'WFControlFlowMode'): setting(body, '-- ' + indent + '   ', k, prm[k])
        has = bool(body or script)
        if i > 0 and (prev or has): out.append('')
        out.append(f'-- {indent}{i + 1}. {name}')
        out.extend(body)
        if script: out.append(script)
        prev = has
    return '\n'.join(out) + '\n'


res = collections.Counter(); diffs = []
for n in sorted(os.listdir(os.path.join(D, 'files'))):
    f = os.path.join(D, 'files', n); b = open(f, 'rb').read()
    try:
        signed = b[:4] == b'AEA1'
        p = plistlib.loads(unsign(b) if signed else b)
    except Exception:
        res['not a shortcut' if not b.startswith(b'AEA1') else 'python cannot read'] += 1; continue
    if not isinstance(p, dict) or not isinstance(p.get('WFWorkflowActions'), list):
        res['not a shortcut'] += 1; continue
    res['signed' if signed else 'binary' if b[:6] == b'bplist' else 'xml'] += 1
    r = subprocess.run([sv, f], capture_output=True, stdin=subprocess.DEVNULL, timeout=30)
    if r.stdout.decode('utf-8', 'replace') == expected(p): res['match'] += 1
    else: res['differs'] += 1; diffs.append((n, r.stderr.decode()[:100]))
print(dict(res))
for n, e in diffs[:15]: print('DIFF', n, e)
