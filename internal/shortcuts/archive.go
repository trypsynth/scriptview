package shortcuts

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/trypsynth/scriptview/internal/lzfse"
)

// maxSize caps the size of a shortcut's archive, decompressed.
const maxSize = 64 << 20

// unwrapAEA returns the contents of an Apple Encrypted Archive (AEA1) with
// profile 0, which signs its contents but doesn't encrypt them. Shortcuts
// writes signed shortcuts this way.
//
// The file starts with the magic AEA1, the profile in 3 bytes and the
// scrypt strength in 1, and the size of the authentication data, which
// follows: for a shortcut, a property list with the signing certificates.
// Then come the signature, 128 bytes, a random key, 32, a salt, 32, the
// root header's HMAC, 32, the root header, 48, and the first cluster's
// HMAC, 32.
//
// The root header gives the size of the contents, the size of the whole
// file, the size of a segment, the number of segments in a cluster, the
// compression, and the kind of checksum. The contents are in segments,
// each compressed on its own, and the segments are in clusters. A cluster
// starts with a header for each of its segments: its size, its size
// compressed, and its checksum. Then comes the next cluster's HMAC, an
// HMAC for each segment, and the segments' data.
func unwrapAEA(data []byte) ([]byte, error) {
	if len(data) < 12 || !bytes.HasPrefix(data, []byte("AEA1")) {
		return nil, errors.New("not a signed shortcut")
	}
	if profile := binary.LittleEndian.Uint32(data[4:]) & 0xffffff; profile != 0 {
		return nil, fmt.Errorf("an encrypted archive (profile %d), which scriptview can't read", profile)
	}
	authSize := int(binary.LittleEndian.Uint32(data[8:]))
	p := 12 + authSize
	const rootOff = 128 + 32 + 32 + 32 // signature, key, salt, root header HMAC
	if authSize < 0 || authSize > len(data) || p+rootOff+48+32 > len(data) {
		return nil, errAEA
	}
	root := data[p+rootOff:]
	size := binary.LittleEndian.Uint64(root)
	segSize := binary.LittleEndian.Uint32(root[16:])
	perCluster := int(binary.LittleEndian.Uint32(root[20:]))
	compression := root[24]
	sumSize, ok := map[byte]int{0: 0, 1: 8, 2: 32}[root[25]]
	if !ok || size > maxSize || perCluster < 1 || perCluster > 1<<16 || segSize == 0 {
		return nil, errAEA
	}
	p += rootOff + 48 + 32
	var out []byte
	for uint64(len(out)) < size {
		headers := p
		p += perCluster*(8+sumSize) + 32 + perCluster*32
		if p > len(data) {
			return nil, errAEA
		}
		for i := range perCluster {
			h := data[headers+i*(8+sumSize):]
			orig := int(binary.LittleEndian.Uint32(h))
			raw := int(binary.LittleEndian.Uint32(h[4:]))
			if orig == 0 {
				break
			}
			if raw > len(data)-p || uint64(len(out)+orig) > size {
				return nil, errAEA
			}
			seg := data[p : p+raw]
			p += raw
			switch {
			case raw == orig:
				out = append(out, seg...)
			case compression == 'e': // LZFSE
				d, err := lzfse.Decode(seg, orig)
				if err != nil {
					return nil, err
				}
				if len(d) != orig {
					return nil, errAEA
				}
				out = append(out, d...)
			default:
				return nil, fmt.Errorf("an archive compressed with %q, which scriptview can't read", compression)
			}
		}
	}
	return out, nil
}

var errAEA = errors.New("bad signed shortcut")

// archiveFile returns the data of the file at path in an Apple Archive.
//
// An Apple Archive is a series of entries. Each starts with the magic AA01
// (or YAA1, in older archives) and the size of its header, which holds
// fields: a key of three letters and a subtype, such as TYP1 for the
// entry's type in 1 byte, PATP for its path, and DATA for its data. The
// subtype gives the field's size: 1, 2, 4, or 8 for a number of that many
// bytes; P for text, after its size in 2 bytes; T and S for times, of 12
// and 8 bytes; F to J for checksums; * for a flag with no value; and A, B,
// and C for a blob, whose size is in 2, 4, or 8 bytes. The blobs follow
// the header, in the order of their fields.
func archiveFile(a []byte, path string) ([]byte, error) {
	for len(a) > 0 {
		if len(a) < 6 || !bytes.HasPrefix(a, []byte("AA01")) && !bytes.HasPrefix(a, []byte("YAA1")) {
			return nil, errArchive
		}
		hsize := int(binary.LittleEndian.Uint16(a[4:]))
		if hsize < 6 || hsize > len(a) {
			return nil, errArchive
		}
		h := a[6:hsize]
		var typ byte
		var pat string
		var blobs []uint64
		dataBlob := -1
		for len(h) > 0 {
			if len(h) < 4 {
				return nil, errArchive
			}
			key, sub := string(h[:3]), h[3]
			h = h[4:]
			n := 0
			switch sub {
			case '*':
			case '1', '2', '4', '8':
				n = int(sub - '0')
			case 'T':
				n = 12
			case 'S':
				n = 8
			case 'F':
				n = 4
			case 'G':
				n = 20
			case 'H':
				n = 32
			case 'I':
				n = 48
			case 'J':
				n = 64
			case 'P':
				if len(h) < 2 {
					return nil, errArchive
				}
				n = 2 + int(binary.LittleEndian.Uint16(h))
			case 'A', 'B', 'C':
				n = map[byte]int{'A': 2, 'B': 4, 'C': 8}[sub]
			default:
				return nil, errArchive
			}
			if n > len(h) {
				return nil, errArchive
			}
			v := h[:n]
			h = h[n:]
			switch {
			case key == "TYP" && sub == '1':
				typ = v[0]
			case key == "PAT" && sub == 'P':
				pat = string(v[2:])
			case sub == 'A' || sub == 'B' || sub == 'C':
				var size uint64
				for i := n - 1; i >= 0; i-- {
					size = size<<8 | uint64(v[i])
				}
				if key == "DAT" {
					dataBlob = len(blobs)
				}
				blobs = append(blobs, size)
			}
		}
		a = a[hsize:]
		var off uint64
		for i, size := range blobs {
			if size > uint64(len(a))-off {
				return nil, errArchive
			}
			if i == dataBlob && typ == 'F' && pat == path {
				return a[off : off+size], nil
			}
			off += size
		}
		a = a[off:]
	}
	return nil, fmt.Errorf("no %s in the archive", path)
}

var errArchive = errors.New("bad Apple Archive")
