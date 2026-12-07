#!/usr/bin/env python3
"""Collect SuperCard projects and standalones from Wayback Machine downloads.

    python3 -I collect_wayback.py HFSEXTRACT LIST CORPUS WORK

HFSEXTRACT is tools/corpus/hfsextract, built. LIST has lines "URL TIMESTAMP",
from the Wayback Machine's CDX search. Each file is fetched raw (id_), one at
a time, with a pause, into its own fresh folder under WORK, and unpacked with
unar (nested archives too, forks as AppleDouble ._ files), tar for pax
packages, and hfsextract -dump for disk images.
Files whose type is a SuperCard type, or whose data fork starts with a
project header, are saved to CORPUS/files as MacBinary II (or as a bare
data fork if there is no Finder info or resource fork), named by the first
12 hex digits of SHA-1. Files whose data fork already appears in the corpus
are skipped. CORPUS/index.jsonl gets a line per new file. WORK/done.txt
lists finished URLs.
"""
import hashlib, json, os, shutil, struct, subprocess, sys, time

HFSEXTRACT = None
TYPES = {'MDOC', 'MDO3', 'MDOX', 'MDPX', 'MDTX', 'MDTx'}
AGENT = 'scriptview-corpus'
ARCH_EXT = ('.sit', '.sea', '.hqx', '.bin', '.cpt', '.zip', '.rar', '.7z', '.lzh', '.gz', '.tar', '.tgz', '.bz2')
IMG_EXT = ('.dmg', '.img', '.smi', '.image', '.dsk', '.iso', '.toast', '.cdr', '.ima', '.dc42', '.hfs')


def looks_like_project(d):
    if len(d) < 0x600: return False
    major, minor, size = struct.unpack('>HHI', d[:8])
    n = struct.unpack('>I', d[16:20])[0]
    return major in (1, 2) and minor < 16 and n and n % 128 == 0 and 0x400 + 4 * n <= size


def macbinary_forks(b):
    """Return (data, rsrc, type, creator) if b is MacBinary, else None."""
    if len(b) < 128 or b[0] != 0 or b[74] != 0 or not 1 <= b[1] <= 63: return None
    dl, rl = struct.unpack('>II', b[83:91])
    if dl > len(b) or dl > 1 << 30: return None
    d = b[128:128 + dl]
    roff = 128 + (dl + 127) // 128 * 128
    return d, b[roff:roff + rl], b[65:69].decode('mac_roman'), b[69:73].decode('mac_roman')


def crc16(b):
    c = 0
    for x in b:
        c ^= x << 8
        for _ in range(8):
            c = (c << 1) ^ 0x1021 if c & 0x8000 else c << 1
            c &= 0xFFFF
    return c


def macbinary(name, data, rsrc, finfo):
    nb = name.encode('mac_roman', 'replace')[:63]
    h = bytearray(128)
    h[1] = len(nb); h[2:2 + len(nb)] = nb
    h[65:65 + 8] = finfo[:8].ljust(8, b'\0')
    h[73] = finfo[8] if len(finfo) > 8 else 0
    h[83:91] = struct.pack('>II', len(data), len(rsrc))
    h[101] = finfo[9] if len(finfo) > 9 else 0
    h[122] = h[123] = 129
    h[124:126] = struct.pack('>H', crc16(bytes(h[:124])))
    pad = lambda x: x + b'\0' * (-len(x) % 128)
    return bytes(h) + pad(data) + pad(rsrc)


def appledouble(path):
    """Return (finderinfo, rsrc) from an AppleDouble file."""
    try: b = open(path, 'rb').read()
    except OSError: return b'', b''
    if b[:4] not in (b'\x00\x05\x16\x07', b'\x00\x05\x16\x00'): return b'', b''
    n = struct.unpack('>H', b[24:26])[0]
    fi = rs = b''
    for i in range(n):
        eid, off, ln = struct.unpack('>III', b[26 + 12 * i:38 + 12 * i])
        if eid == 9: fi = b[off:off + ln]
        elif eid == 2: rs = b[off:off + ln]
    return fi, rs


def fetch(url, ts, dest, log):
    wb = f'https://web.archive.org/web/{ts}id_/{url}'
    for i in range(6):
        time.sleep(1.5)
        r = subprocess.run(['curl', '-sS', '-L', '-m', '900', '-A', AGENT, '-o', dest, '-w', '%{http_code}', wb],
                           capture_output=True, text=True, stdin=subprocess.DEVNULL)
        code = r.stdout.strip()
        if code == '200': return True
        log(f'  http {code} {r.stderr.strip()[:100]}')
        if code in ('429', '503', '000', '502', '504'):
            time.sleep(300 if code in ('429', '503') else 30)
            continue
        return False
    raise SystemExit('archive.org keeps refusing; stopping')


def is_archive(path, name):
    low = name.lower()
    try: head = open(path, 'rb').read(132)
    except OSError: return False
    if low.endswith(ARCH_EXT): return True
    return (head[:4] in (b'SIT!', b'StuF', b'PK\x03\x04') or head[:2] == b'\x1f\x8b'
            or b'(This file must be converted with BinHex' in head
            or (len(head) >= 128 and head[0] == 0 and head[74] == 0 and 1 <= head[1] <= 63 and head[82] == 0))


def is_image(path, name):
    if name.lower().endswith(IMG_EXT): return True
    try:
        with open(path, 'rb') as f:
            f.seek(1024); sig = f.read(2)
            f.seek(-512, 2); tail = f.read(4)
    except OSError: return False
    return sig in (b'BD', b'H+', b'HX') or tail == b'koly'


def main():
    global HFSEXTRACT
    HFSEXTRACT, lst, corpus, work = sys.argv[1:5]
    files_dir = os.path.join(corpus, 'files')
    have = set(os.listdir(files_dir))
    hd_path = os.path.join(work, 'have_data.txt')
    if os.path.exists(hd_path):
        have_data = set(open(hd_path).read().split())
    else:
        have_data = set()
        for n in have:
            b = open(os.path.join(files_dir, n), 'rb').read()
            m = macbinary_forks(b)
            have_data.add(hashlib.sha1(m[0] if m else b).hexdigest())
        open(hd_path, 'w').write('\n'.join(sorted(have_data)) + '\n')
    done_path = os.path.join(work, 'done.txt')
    done = set(open(done_path).read().split()) if os.path.exists(done_path) else set()
    logf = open(os.path.join(work, 'log.txt'), 'a')
    def log(s):
        print(s, flush=True); logf.write(s + '\n'); logf.flush()
    index = open(os.path.join(corpus, 'index.jsonl'), 'a')
    newlog = open(os.path.join(work, 'new.jsonl'), 'a')
    entries = [l.split() for l in open(lst) if l.strip() and not l.startswith('#')]
    for k, (url, ts) in enumerate(entries):
        if url in done: continue
        d = os.path.join(work, 'job')
        shutil.rmtree(d, ignore_errors=True)
        os.makedirs(d)
        dl = os.path.join(d, 'download')
        fname = url.rstrip('/').rsplit('/', 1)[-1]
        if not fetch(url, ts, dl, log):
            log(f'{k + 1}/{len(entries)} {url}: download failed')
            done_f = open(done_path, 'a'); done_f.write(url + '\n'); done_f.close()
            shutil.rmtree(d, ignore_errors=True)
            continue
        found = []  # (relpath, data, rsrc, finfo)
        leaves = []

        def consider(rel, data, rsrc, finfo, typ):
            if typ in TYPES or looks_like_project(data):
                found.append((rel, data, rsrc, finfo))

        def descend(out, rel, depth):
            for root, _, names in os.walk(out):
                for n in names:
                    p = os.path.join(root, n)
                    if os.path.islink(p): continue
                    walk(p, rel + '/' + os.path.relpath(p, out), depth + 1)
            shutil.rmtree(out, ignore_errors=True)

        def walk(path, rel, depth):
            name = os.path.basename(rel)
            if name.startswith('._'): return
            try: size = os.path.getsize(path)
            except OSError: return
            fi, rs = appledouble(os.path.join(os.path.dirname(path), '._' + os.path.basename(path)))
            if not fi:
                r = subprocess.run(['xattr', '-px', 'com.apple.FinderInfo', path], capture_output=True, text=True, stdin=subprocess.DEVNULL)
                if r.returncode == 0:
                    try: fi = bytes.fromhex(r.stdout.replace(' ', '').replace('\n', ''))[:10]
                    except ValueError: fi = b''
            typ = fi[:4].decode('mac_roman') if len(fi) >= 4 else ''
            if depth < 6 and size and name.lower().endswith(('.pax.gz', '.pax', '.cpio.gz', '.cpio')):
                out = path + '.pax'
                os.makedirs(out)
                subprocess.run(['nice', 'tar', '-x', '--no-mac-metadata', '-f', path, '-C', out], capture_output=True, stdin=subprocess.DEVNULL, timeout=1800)
                descend(out, rel, depth)
                return
            if depth < 6 and size and (is_archive(path, name) or typ in ('SIT!', 'SITD', 'SIT5', 'PACT', 'APPL') and size < (1 << 31)):
                # Try unar; if it unpacks anything, recurse into it instead.
                out = path + '.unar'
                os.makedirs(out)
                subprocess.run(['nice', 'unar', '-q', '-f', '-D', '-k', 'hidden', '-p', '', '-o', out, path],
                               capture_output=True, stdin=subprocess.DEVNULL, timeout=1800)
                inner = [n for n in os.listdir(out)]
                if inner and not (len(inner) == 1 and typ == 'APPL' and not is_archive(path, name)):
                    descend(out, rel, depth)
                    return
                shutil.rmtree(out, ignore_errors=True)
            if size and depth < 6 and (typ in ('dImg', 'hImg', 'rohd') or is_image(path, name)):
                tmp = path + '.hfs'
                os.makedirs(tmp)
                subprocess.run(['nice', HFSEXTRACT, '-dump', tmp, path], capture_output=True, stdin=subprocess.DEVNULL, timeout=1800)
                if os.listdir(tmp):
                    descend(tmp, rel, depth)
                    return
                shutil.rmtree(tmp, ignore_errors=True)
            leaves.append(f'{rel} [{fi[:8].decode("mac_roman", "replace")}] {size}')
            if size < 0x600 and typ not in TYPES: return
            with open(path, 'rb') as f: data = f.read()
            m = macbinary_forks(data) if not typ else None
            if m and (m[2] in TYPES or looks_like_project(m[0])):
                found.append((rel, m[0], m[1], (m[2] + m[3]).encode('mac_roman')))
                return
            consider(rel, data, rs, fi, typ)

        try:
            walk(dl, fname, 0)
        except Exception as e:
            log(f'  error: {e!r}')
        new = 0
        if not found:
            for x in leaves[:4]: log('    leaf: ' + x)
        for rel, data, rsrc, finfo in found:
            dh = hashlib.sha1(data).hexdigest()
            if dh in have_data: continue
            typ = finfo[:4].decode('mac_roman') if len(finfo) >= 4 else ''
            cre = finfo[4:8].decode('mac_roman') if len(finfo) >= 8 else ''
            if finfo or rsrc:
                blob = macbinary(os.path.basename(rel), data, rsrc, finfo)
            else:
                blob = data
            name = hashlib.sha1(blob).hexdigest()[:12]
            have_data.add(dh)
            if name in have: continue
            with open(os.path.join(files_dir, name), 'wb') as f: f.write(blob)
            have.add(name); new += 1
            rec = {'sha': name, 'item': None, 'disc': f'wayback:{url}', 'path': rel, 'type': typ or None, 'creator': cre or None}
            index.write(json.dumps(rec, ensure_ascii=False) + '\n'); index.flush()
            newlog.write(json.dumps(dict(rec, ts=ts, projectlike=looks_like_project(data)), ensure_ascii=False) + '\n'); newlog.flush()
        shutil.rmtree(d, ignore_errors=True)
        with open(done_path, 'a') as done_f: done_f.write(url + '\n')
        log(f'{k + 1}/{len(entries)} {url}: {len(found)} SuperCard files, {new} new')
    log('done')


if __name__ == '__main__':
    main()
