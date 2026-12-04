#!/usr/bin/env python3
"""Collect SuperCard standalones from discmaster.textfiles.com.

    collect_supercard_apps.py OUTDIR

A standalone is an application with any creator, whose data fork holds a
SuperCard project, so no search finds it by type. For each disc that has
SuperCard projects, as OUTDIR/index.jsonl lists them (collect_discmaster.py
detection=MDOC OUTDIR ... writes it), this lists the disc's applications and
fetches the first 160 bytes of each. discmaster serves an application in
MacBinary, so its data fork starts at 128, and when that starts like a
project's header, the whole file is downloaded into OUTDIR/files, named by
the first 12 hex digits of its SHA-1 hash. OUTDIR/apps-items.txt lists the
discs done, so a run picks up where the last one stopped.
"""
import hashlib, json, os, struct, sys, time, urllib.parse, urllib.request

SITE = 'https://discmaster.textfiles.com'
AGENT = 'scriptview-corpus'


def get(url, rng=None, tries=5):
    headers = {'User-Agent': AGENT}
    if rng: headers['Range'] = 'bytes=%d-%d' % rng
    for i in range(tries):
        try:
            with urllib.request.urlopen(urllib.request.Request(url, headers=headers), timeout=300) as r:
                return r.read()
        except Exception as e:
            print(f'  retry {i + 1}: {e}', flush=True)
            time.sleep(10 * (i + 1))
    return None


def looks_like_project(b):
    """b is the first 160 bytes of a MacBinary file: is its data fork a
    project's header? The version is 1.x or 2.x, and the block table's size
    is a multiple of 128 that fits in the project's length."""
    if len(b) < 160: return False
    d = b[128:] if b[0] == 0 and b[74] == 0 else b  # MacBinary, or a bare data fork
    major, minor, size = struct.unpack('>HHI', d[:8])
    n = struct.unpack('>I', d[16:20])[0]
    return major in (1, 2) and minor < 16 and n and n % 128 == 0 and 0x400 + 4 * n <= size


def main():
    out = sys.argv[1]
    os.makedirs(os.path.join(out, 'files'), exist_ok=True)
    items = sorted({json.loads(l).get('item') for l in open(os.path.join(out, 'index.jsonl'))} - {None})
    done_path = os.path.join(out, 'apps-items.txt')
    done = set(open(done_path).read().split()) if os.path.exists(done_path) else set()
    index, done_f = open(os.path.join(out, 'index.jsonl'), 'a'), open(done_path, 'a')
    have = set(os.listdir(os.path.join(out, 'files')))
    for k, item in enumerate(items):
        if str(item) in done: continue
        apps, page = [], 0
        while True:
            q = urllib.parse.urlencode({'itemid': item, 'format': 'macOSExecutable', 'limit': 1000, 'pageNum': page, 'outputAs': 'json'})
            d = get(f'{SITE}/search?{q}')
            rs = json.loads(d) if d else []
            apps += rs
            if len(rs) < 1000: break
            page += 1
        found = 0
        for a in apps:
            if a.get('size', 0) < 128 + 0x600: continue
            url = f"{SITE}/file/{a['itemid']}/{urllib.parse.quote(a['fileid'])}"
            head = get(url, (0, 159))
            if not head or not looks_like_project(head): continue
            b = get(url)
            if not b: continue
            name = hashlib.sha1(b).hexdigest()[:12]
            if name not in have:
                with open(os.path.join(out, 'files', name), 'wb') as f: f.write(b)
                have.add(name)
            index.write(json.dumps({'sha': name, 'item': a['itemid'], 'disc': a.get('itemName'), 'path': a['fileid'],
                                    'type': 'APPL', 'creator': (a.get('idMeta') or {}).get('macFileCreator')}, ensure_ascii=False) + '\n')
            found += 1
        index.flush()
        done_f.write(f'{item}\n'); done_f.flush()
        print(f'{k + 1}/{len(items)} disc {item}: {len(apps)} applications, {found} standalones', flush=True)
    print('done')


if __name__ == '__main__':
    main()
