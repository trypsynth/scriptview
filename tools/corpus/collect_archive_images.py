#!/usr/bin/env python3
"""Collect files from the classic Mac disk images in archive.org items.

    collect_archive_images.py HFSEXTRACT QUERY OUTDIR [hfsextract options]

QUERY is an archive.org search, such as collection:hypercardstacks for
HyperCard Online, whose items each hold a disk image with one stack, or @FILE,
a file that lists archive.org items, one to a line, or URLs of files to
download, such as the Asimov archive's. For each item, the script downloads
its disk images (.img, .dsk, .image, .hfs, .iso, .toast, .dmg, .cdr, .bin,
.po, .2mg, and archives: .zip, and with unar, .sit, .sea, .hqx, .rar, .7z,
and .lzh), has hfsextract (tools/corpus/hfsextract) copy the files
that its options ask for into OUTDIR/files, and deletes the images, so the
corpus takes only the space of the files. OUTDIR/index.jsonl gets hfsextract's
lines, with the item added, OUTDIR/items.txt the items done, and
OUTDIR/images.txt the images done in items that aren't, which a run skips. An item
whose download failed is left out, so the next run tries it again, and a run
picks up where the last one stopped. Images over 1 GB are skipped.

A raw CD image, with 2,352-byte sectors, as in .bin files, is cut down to its
2,048 bytes of data in each sector first. An Apple II ProDOS disk (.po, .2mg),
which hfsextract doesn't read, is read here instead, and the files on it that
start like a HyperCard IIGS stack are copied. An archive is unpacked with unar,
which keeps classic files' resource forks and types on macOS: the disk images
in it are read as above, and the other files are put in an HFS+ image with
hdiutil makehybrid, for hfsextract to read.

For example, for HyperCard Online's stacks, by their type and by their header, which
finds the stacks saved as applications too:

    go build -o /tmp/hfsextract ./tools/corpus/hfsextract
    collect_archive_images.py /tmp/hfsextract collection:hypercardstacks corpus/stacks -types STAK -stacks
"""
import hashlib, json, os, struct, subprocess, sys, tempfile, time, urllib.parse, urllib.request, zipfile

AGENT = 'scriptview-corpus'
ARCHIVES = ('.sit', '.sea', '.hqx', '.rar', '.7z', '.lzh', '.cpt')
IMAGES = ('.img', '.dsk', '.image', '.dc42', '.hfs', '.iso', '.toast', '.dmg', '.cdr', '.bin', '.po', '.2mg', '.zip') + ARCHIVES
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


SYNC = b'\x00' + b'\xff' * 10 + b'\x00'


def uncook(path):
    """Cut a raw CD image, with 2,352-byte sectors, down to each sector's
    2,048 bytes of data, in place. Mode 1 sectors have their data at 16, and
    Mode 2 Form 1 sectors at 24."""
    with open(path, 'rb') as f:
        if f.read(12) != SYNC: return
        f.seek(15)
        start = 24 if f.read(1) == b'\x02' else 16
        f.seek(0)
        with open(path + '.iso', 'wb') as out:
            while sector := f.read(2352):
                out.write(sector[start:start + 2048])
    os.replace(path + '.iso', path)


def prodos_files(data):
    """Yield (path, file type, aux type, data fork) for each file on a ProDOS
    disk, in ProDOS block order."""
    if data[:4] == b'2IMG':
        if struct.unpack_from('<I', data, 12)[0] != 1: return  # not ProDOS order
        off, size = struct.unpack_from('<II', data, 0x18)
        data = data[off:off + size]
    nblocks = len(data) // 512

    def block(n):
        return data[n * 512:n * 512 + 512] if 0 < n < nblocks else bytes(512)

    def read(storage, key, eof):
        if storage == 1:
            return block(key)[:eof]
        if storage == 2:
            idx = block(key)
            return b''.join(block(idx[i] | idx[256 + i] << 8) for i in range(256))[:eof]
        if storage == 3:
            master, out = block(key), []
            for j in range(128):
                k = master[j] | master[256 + j] << 8
                idx = block(k) if k else bytes(512)
                out += [block(idx[i] | idx[256 + i] << 8) for i in range(256)]
                if len(out) * 512 >= eof: break
            return b''.join(out)[:eof]
        return b''

    seen = set()

    def walk(key, prefix):
        first = True
        while key and key not in seen and key < nblocks:
            seen.add(key)
            b = block(key)
            entry_len, per_block = (b[0x23], b[0x24]) if first else (entry_len, per_block)
            if not entry_len: return
            for i in range(per_block):
                if first and i == 0: continue  # the directory's header
                e = b[4 + i * entry_len:4 + (i + 1) * entry_len]
                if len(e) < 0x27 or not e[0] >> 4: continue
                storage, name = e[0] >> 4, e[1:1 + (e[0] & 15)].decode('latin-1')
                ftype, fkey = e[0x10], struct.unpack_from('<H', e, 0x11)[0]
                eof = e[0x15] | e[0x16] << 8 | e[0x17] << 16
                aux = struct.unpack_from('<H', e, 0x1F)[0]
                if storage == 0xD:
                    yield from walk(fkey, prefix + name + '/')
                elif storage == 5:  # a file with a resource fork: its data fork
                    x = block(fkey)
                    yield prefix + name, ftype, aux, read(x[0], struct.unpack_from('<H', x, 1)[0], x[5] | x[6] << 8 | x[7] << 16)
                elif storage in (1, 2, 3):
                    yield prefix + name, ftype, aux, read(storage, fkey, eof)
            first = False
            key = struct.unpack_from('<H', b, 2)[0]

    yield from walk(2, '/')


def prodos_stacks(path, out):
    """Copy the HyperCard IIGS stacks off a ProDOS disk into out/files, and
    return their index records."""
    data = open(path, 'rb').read()
    recs = []
    try:
        for name, ftype, aux, fork in prodos_files(data):
            if fork[4:8] != b'STAK': continue
            h = hashlib.sha1(fork).hexdigest()[:12]
            dest = os.path.join(out, 'files', h)
            if not os.path.exists(dest):
                with open(dest, 'wb') as f: f.write(fork)
            recs.append({'path': name, 'type': f'${ftype:02X}', 'aux': f'${aux:04X}', 'sha': h})
    except (IndexError, struct.error):
        pass
    return recs


def needs_unar(path):
    """Report whether a zip file holds anything but disk images: classic Mac
    files, whose resource forks only unar puts back, or files such as stacks,
    which hfsextract reads only from a disk image."""
    try:
        names = [n for n in zipfile.ZipFile(path).namelist() if not n.endswith('/')]
    except zipfile.BadZipFile:
        return False
    return any(not n.lower().endswith(IMAGES) for n in names)


def unpack(tool, out, opts, path, name):
    """Unpack an archive with unar, and copy what opts ask for out of the disk
    images in it and out of its other files."""
    recs = []
    with tempfile.TemporaryDirectory() as tmp:
        files = os.path.join(tmp, 'files')
        try:
            subprocess.run(['unar', '-q', '-f', '-D', '-p', '', '-o', files, path], capture_output=True, stdin=subprocess.DEVNULL, timeout=3600)
        except subprocess.TimeoutExpired:
            pass  # take what it unpacked
        loose = False
        for root, _, names in os.walk(files):
            for n in names:
                p = os.path.join(root, n)
                rel = os.path.relpath(p, files)
                raw_cd = open(p, 'rb').read(12) == SYNC
                if n.lower().endswith(IMAGES) and (raw_cd or not n.lower().endswith('.bin')) and os.path.getsize(p) <= MAX:
                    for rec in extract(tool, out, opts, p, n):
                        rec['image'] = name + '/' + rel
                        recs.append(rec)
                    os.remove(p)
                else:
                    loose = True
        if loose:
            hybrid = os.path.join(tmp, 'loose.dmg')
            subprocess.run(['hdiutil', 'makehybrid', '-quiet', '-hfs', '-o', hybrid, files], capture_output=True, stdin=subprocess.DEVNULL)
            if os.path.exists(hybrid):
                r = subprocess.run([tool, '-out', out, *opts, hybrid], capture_output=True, text=True)
                recs += [dict(json.loads(line), image=name) for line in r.stdout.splitlines()]
    return recs


def extract(tool, out, opts, path, name):
    """Copy the files that opts ask for out of the image at path, whose name
    in its item is name, and return their index records."""
    low = name.lower()
    if low.endswith(ARCHIVES) or low.endswith('.zip') and needs_unar(path):
        return unpack(tool, out, opts, path, name)
    if low.endswith('.zip'):
        recs = []
        try:
            z = zipfile.ZipFile(path)
        except zipfile.BadZipFile:
            return recs
        for info in z.infolist():
            inner = info.filename.lower()
            if info.is_dir() or not inner.endswith(IMAGES) or inner.endswith('.zip') or info.file_size > MAX: continue
            sub = path + '.inner'
            with z.open(info) as src, open(sub, 'wb') as dst:
                while chunk := src.read(1 << 20): dst.write(chunk)
            for rec in extract(tool, out, opts, sub, info.filename):
                rec['image'] = name + '/' + rec.get('image', info.filename)
                recs.append(rec)
            os.remove(sub)
        return recs
    if low.endswith(('.po', '.2mg')) or (low.endswith('.dsk') and os.path.getsize(path) in (143360, 819200)):
        return [dict(r, image=name) for r in prodos_stacks(path, out)]
    uncook(path)
    r = subprocess.run([tool, '-out', out, *opts, path], capture_output=True, text=True, stdin=subprocess.DEVNULL)
    return [dict(json.loads(line), image=name) for line in r.stdout.splitlines()]


def item_files(ident):
    """Return the item's files as (name, URL, size), or None if its metadata
    didn't download. An item that is a URL is that one file."""
    if ident.startswith(('http://', 'https://')):
        return [(urllib.parse.unquote(ident.rsplit('/', 1)[1]), ident, 0)]
    meta = fetch(f'https://archive.org/metadata/{urllib.parse.quote(ident)}')
    if not meta: return None
    return [(f['name'], f'https://archive.org/download/{urllib.parse.quote(ident)}/{urllib.parse.quote(f["name"])}', int(f.get('size') or 0))
            for f in json.loads(meta).get('files', []) if 'name' in f]


def main():
    tool, query, out, opts = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4:]
    os.makedirs(out, exist_ok=True)
    done_path = os.path.join(out, 'items.txt')
    done = set(open(done_path).read().split()) if os.path.exists(done_path) else set()
    index, done_f = open(os.path.join(out, 'index.jsonl'), 'a'), open(done_path, 'a')
    images_path = os.path.join(out, 'images.txt')
    images_done = set(open(images_path).read().splitlines()) if os.path.exists(images_path) else set()
    images_f = open(images_path, 'a')
    if query.startswith('@'):
        ids = [l.split('#')[0].strip() for l in open(query[1:])]
        ids = [i for i in ids if i]
    else:
        ids = items(query)
    print(f'{len(ids)} items, {len(done)} done', flush=True)
    for n, ident in enumerate(ids):
        if ident in done: continue
        files = item_files(ident)
        found, failed = 0, files is None
        with tempfile.TemporaryDirectory() as tmp:
            sizes = set()
            for name, url, size in files or []:
                if not name.lower().endswith(IMAGES) or size > MAX: continue
                if size:  # the same disc twice, such as X.bin and X.img
                    if size in sizes: continue
                    sizes.add(size)
                path = os.path.join(tmp, 'image')
                if url in images_done: continue
                if not download(url, path):
                    failed = True
                    continue
                for rec in extract(tool, out, opts, path, name):
                    rec['item'] = ident
                    index.write(json.dumps(rec, ensure_ascii=False) + '\n'); found += 1
                os.remove(path)
                index.flush()
                images_f.write(url + '\n'); images_f.flush()
        index.flush()
        if failed:  # left out of items.txt, so the next run tries it again
            print(f'{n + 1}/{len(ids)} {ident}: FAILED, {found} files', flush=True)
            continue
        done_f.write(ident + '\n'); done_f.flush()
        print(f'{n + 1}/{len(ids)} {ident}: {found} files', flush=True)
    print('done')


if __name__ == '__main__':
    main()
