#!/usr/bin/env python3
"""Collect files from the classic Mac disk images in archive.org items.

    collect_archive_images.py HFSEXTRACT QUERY OUTDIR [hfsextract options]

QUERY is an archive.org search, such as collection:hypercardstacks for
HyperCard Online, whose items each hold a disk image with one stack. For each
item, the script downloads its disk images (.img, .dsk, .image, .hfs, .iso,
.toast, .dmg, .cdr), has hfsextract (tools/corpus/hfsextract) copy the files
that its options ask for into OUTDIR/files, and deletes the images, so the
corpus takes only the space of the files. OUTDIR/index.jsonl gets hfsextract's
lines, with the item added, and OUTDIR/items.txt the items done. An item
whose download failed is left out, so the next run tries it again, and a run
picks up where the last one stopped. Images over 1 GB are skipped.

For example, for HyperCard Online's stacks, by their type and by their header, which
finds the stacks saved as applications too:

    go build -o /tmp/hfsextract ./tools/corpus/hfsextract
    collect_archive_images.py /tmp/hfsextract collection:hypercardstacks corpus/stacks -types STAK -stacks
"""
import json, os, subprocess, sys, tempfile, time, urllib.parse, urllib.request

AGENT = 'scriptview-corpus'
IMAGES = ('.img', '.dsk', '.image', '.hfs', '.iso', '.toast', '.dmg', '.cdr')
MAX = 1 << 30


def fetch(url, tries=5):
    for i in range(tries):
        try:
            with urllib.request.urlopen(urllib.request.Request(url, headers={'User-Agent': AGENT}), timeout=600) as r:
                return r.read()
        except Exception as e:
            print(f'  retry {i + 1}: {url}: {e}', flush=True)
            time.sleep(10 * (i + 1))
    return None


def items(query):
    out, cursor = [], None
    while True:
        q = {'q': query, 'fields': 'identifier', 'count': 10000}
        if cursor: q['cursor'] = cursor
        d = json.loads(fetch('https://archive.org/services/search/v1/scrape?' + urllib.parse.urlencode(q)))
        out += [x['identifier'] for x in d.get('items', [])]
        cursor = d.get('cursor')
        if not cursor: return out


def download(url, path):
    for i in range(5):
        try:
            req = urllib.request.Request(url, headers={'User-Agent': AGENT})
            with urllib.request.urlopen(req, timeout=600) as r, open(path, 'wb') as f:
                while chunk := r.read(1 << 20):
                    f.write(chunk)
            return True
        except Exception as e:
            print(f'  retry {i + 1}: {url}: {e}', flush=True)
            time.sleep(10 * (i + 1))
    return False


def main():
    tool, query, out, opts = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4:]
    os.makedirs(out, exist_ok=True)
    done_path = os.path.join(out, 'items.txt')
    done = set(open(done_path).read().split()) if os.path.exists(done_path) else set()
    index, done_f = open(os.path.join(out, 'index.jsonl'), 'a'), open(done_path, 'a')
    ids = items(query)
    print(f'{len(ids)} items, {len(done)} done', flush=True)
    for n, ident in enumerate(ids):
        if ident in done: continue
        meta = fetch(f'https://archive.org/metadata/{urllib.parse.quote(ident)}')
        files = json.loads(meta).get('files', []) if meta else []
        found, failed = 0, not meta
        with tempfile.TemporaryDirectory() as tmp:
            for f in files:
                name = f.get('name', '')
                if not name.lower().endswith(IMAGES) or int(f.get('size') or 0) > MAX: continue
                path = os.path.join(tmp, 'image')
                url = f'https://archive.org/download/{urllib.parse.quote(ident)}/{urllib.parse.quote(name)}'
                if not download(url, path):
                    failed = True
                    continue
                r = subprocess.run([tool, '-out', out, *opts, path], capture_output=True, text=True)
                for line in r.stdout.splitlines():
                    rec = json.loads(line); rec['item'] = ident; rec['image'] = name
                    index.write(json.dumps(rec, ensure_ascii=False) + '\n'); found += 1
                os.remove(path)
        index.flush()
        if failed:  # left out of items.txt, so the next run tries it again
            print(f'{n + 1}/{len(ids)} {ident}: FAILED, {found} files', flush=True)
            continue
        done_f.write(ident + '\n'); done_f.flush()
        print(f'{n + 1}/{len(ids)} {ident}: {found} files', flush=True)
    print('done')


if __name__ == '__main__':
    main()
