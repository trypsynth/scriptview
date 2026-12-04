#!/usr/bin/env python3
"""Collect the files of one format from discmaster.textfiles.com.

    collect_discmaster.py FORMAT OUTDIR
    collect_discmaster.py QUERY OUTDIR [TYPES]

FORMAT is discmaster's name for the format, such as hypercard for HyperCard
stacks or appleScriptCompiled for compiled AppleScripts, which discmaster
takes out of the resource forks of classic files. A QUERY is a search, such
as detection=MDO3, and TYPES a comma-separated list of the Mac file types to
keep, such as MDOC,MDO3 for SuperCard projects: detection searches text, so
it finds other files too. A file that discmaster found in MacBinary is saved
in MacBinary, with its resource fork. The files go in
OUTDIR/files, each named by the first 12 hex digits of its SHA-1 hash, which
removes duplicates, and OUTDIR/index.jsonl gives where each came from: the
disc, discmaster's item ID, and the file's path on the disc.

discmaster removes duplicates itself (dedup), and lists at most about 34,500
results for one search, so the search is split by file size. The page count
comes from the number of matches on the HTML page. Each page of
results comes as JSON, and its files as one .tar.gz. A run picks up where the
last one stopped: the pages it has done are in OUTDIR/pages.txt.
"""
import hashlib, io, re, json, os, sys, tarfile, time, urllib.parse, urllib.request

BASE = 'https://discmaster.textfiles.com/search'
AGENT = 'scriptview-corpus'
PAGE = 100
# Sizes, so that no search has more results than discmaster pages through.
BUCKETS = [(0, 2000), (2001, 10000), (10001, 30000), (30001, 60000), (60001, 120000),
           (120001, 250000), (250001, 600000), (600001, 2000000), (2000001, 0)]


def get(params, tries=5):
    url = BASE + '?' + urllib.parse.urlencode(params)
    for i in range(tries):
        try:
            req = urllib.request.Request(url, headers={'User-Agent': AGENT})
            with urllib.request.urlopen(req, timeout=300) as r:
                return r.read()
        except Exception as e:
            print(f'  retry {i + 1}: {e}', flush=True)
            time.sleep(10 * (i + 1))
    raise RuntimeError('failed: ' + url)


def main():
    fmt, out = sys.argv[1], sys.argv[2]
    query = dict(urllib.parse.parse_qsl(fmt)) if '=' in fmt else {'format': fmt}
    types = set(sys.argv[3].split(',')) if len(sys.argv) > 3 else None
    os.makedirs(os.path.join(out, 'files'), exist_ok=True)
    done_path = os.path.join(out, 'pages.txt')
    done = set(open(done_path).read().split()) if os.path.exists(done_path) else set()
    have = {n for n in os.listdir(os.path.join(out, 'files'))}
    index = open(os.path.join(out, 'index.jsonl'), 'a')
    pages = open(done_path, 'a')
    for lo, hi in BUCKETS:
        page, total = 0, None
        while True:
            key = f'{fmt}|{lo}-{hi}:{page}'
            q = {**query, 'dedup': 'dedup', 'limit': PAGE, 'pageNum': page, 'sizeMin': lo}
            if hi: q['sizeMax'] = hi
            if total is None:
                # dedup takes duplicates out of each page, so a page can
                # have fewer results than the limit with more pages to come.
                m = re.search(rb'([0-9,]+) matches', get({**q, 'limit': 1, 'pageNum': 0}))
                total = int(m[1].replace(b',', b'')) if m else 0
            if page * PAGE >= total:
                break
            if key in done:
                page += 1
                continue
            records = json.loads(get({**q, 'outputAs': 'json'}))
            if not records:
                pages.write(key + '\n'); pages.flush()
                page += 1
                continue
            data = get({**q, 'download': 'true'})
            byname = {}
            for r in records:
                byname.setdefault((r['filename'], r['size']), []).append(r)
            new = 0
            with tarfile.open(fileobj=io.BytesIO(data), mode='r:gz') as tar:
                for m in tar:
                    if not m.isfile():
                        continue
                    b = tar.extractfile(m).read()
                    name = hashlib.sha1(b).hexdigest()[:12]
                    rs = byname.get((os.path.basename(m.name), len(b))) or [{}]
                    r = rs.pop(0) if len(rs) > 1 else rs[0]
                    if types and (r.get('idMeta') or {}).get('macFileType') not in types:
                        continue
                    if name not in have:
                        with open(os.path.join(out, 'files', name), 'wb') as f:
                            f.write(b)
                        have.add(name); new += 1
                    index.write(json.dumps({'sha': name, 'item': r.get('itemid'), 'disc': r.get('itemName'),
                                            'path': r.get('fileid'), 'type': (r.get('idMeta') or {}).get('macFileType'),
                                            'creator': (r.get('idMeta') or {}).get('macFileCreator')}, ensure_ascii=False) + '\n')
            index.flush()
            pages.write(key + '\n'); pages.flush()
            print(f'{fmt} {key}: {len(records)} listed, {new} new, {len(have)} total', flush=True)
            page += 1
            time.sleep(1)
    print(f'done: {len(have)} files')


if __name__ == '__main__':
    main()
