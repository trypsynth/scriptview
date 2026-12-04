package plist

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
	"unicode/utf16"
)

// UID is a reference to an object in a keyed archive, which binary
// property lists can hold.
type UID uint64

// maxObjects caps the values that decodeBinary makes. An object can be
// referred to many times, so a small file can stand for a huge tree.
const maxObjects = 1 << 20

var errBinary = errors.New("bad binary property list")

// decodeBinary reads a binary property list: a header, objects, a table
// of their offsets, and a trailer that gives the sizes of offsets and
// object references, the number of objects, the top one, and where the
// table starts.
func decodeBinary(b []byte) (any, error) {
	if len(b) < 8+32 {
		return nil, errBinary
	}
	t := b[len(b)-32:]
	offSize, refSize := int(t[6]), int(t[7])
	numObjs := binary.BigEndian.Uint64(t[8:])
	top := binary.BigEndian.Uint64(t[16:])
	tableOff := binary.BigEndian.Uint64(t[24:])
	n := uint64(len(b))
	if offSize < 1 || offSize > 8 || refSize < 1 || refSize > 8 ||
		numObjs > n || top >= numObjs || tableOff > n || tableOff+numObjs*uint64(offSize) > n {
		return nil, fmt.Errorf("%w: trailer", errBinary)
	}
	d := &bdecoder{b: b, offSize: offSize, refSize: refSize, numObjs: int(numObjs), tableOff: int(tableOff), open: map[int]bool{}}
	return d.object(int(top), 0)
}

type bdecoder struct {
	b                 []byte
	offSize, refSize  int
	numObjs, tableOff int
	made              int          // values made so far
	open              map[int]bool // the arrays and dictionaries being read, which can't contain themselves
}

// uint reads a big-endian unsigned number.
func uintBE(p []byte) uint64 {
	var v uint64
	for _, c := range p {
		v = v<<8 | uint64(c)
	}
	return v
}

func (d *bdecoder) object(i, depth int) (any, error) {
	if i < 0 || i >= d.numObjs || depth > 512 {
		return nil, fmt.Errorf("%w: object reference", errBinary)
	}
	if d.made++; d.made > maxObjects {
		return nil, fmt.Errorf("%w: too many objects", errBinary)
	}
	off := uintBE(d.b[d.tableOff+i*d.offSize : d.tableOff+(i+1)*d.offSize])
	if off >= uint64(d.tableOff) {
		return nil, fmt.Errorf("%w: object offset", errBinary)
	}
	p := int(off)
	b := d.b[:d.tableOff]
	marker := b[p]
	kind, low := marker>>4, int(marker&0xf)
	p++
	// need checks that n more bytes follow p.
	need := func(n int) error {
		if n < 0 || n > len(b)-p {
			return fmt.Errorf("%w: truncated object", errBinary)
		}
		return nil
	}
	// count reads the count of a string, data, array, or dictionary: low,
	// or an integer object after the marker when low is 0xf.
	count := func() (int, error) {
		if low != 0xf {
			return low, nil
		}
		if err := need(1); err != nil {
			return 0, err
		}
		if b[p]>>4 != 1 {
			return 0, fmt.Errorf("%w: count", errBinary)
		}
		size := 1 << (b[p] & 0xf)
		p++
		if err := need(size); err != nil {
			return 0, err
		}
		v := uintBE(b[p : p+size])
		p += size
		if v > uint64(len(b)) {
			return 0, fmt.Errorf("%w: count", errBinary)
		}
		return int(v), nil
	}
	refs := func(n int) ([]int, error) {
		if n > len(b)/d.refSize {
			return nil, fmt.Errorf("%w: count", errBinary)
		}
		if err := need(n * d.refSize); err != nil {
			return nil, err
		}
		r := make([]int, n)
		for j := range r {
			v := uintBE(b[p+j*d.refSize : p+(j+1)*d.refSize])
			if v >= uint64(d.numObjs) {
				return nil, fmt.Errorf("%w: object reference", errBinary)
			}
			r[j] = int(v)
		}
		p += n * d.refSize
		return r, nil
	}
	switch kind {
	case 0x0:
		switch marker {
		case 0x08:
			return false, nil
		case 0x09:
			return true, nil
		}
		return nil, nil
	case 0x1: // an integer of 1, 2, 4, 8, or 16 bytes
		size := 1 << low
		if size > 16 {
			return nil, fmt.Errorf("%w: integer", errBinary)
		}
		if err := need(size); err != nil {
			return nil, err
		}
		if size == 16 { // the low 8 bytes hold any value that fits
			return int64(binary.BigEndian.Uint64(b[p+8:])), nil
		}
		return int64(uintBE(b[p : p+size])), nil
	case 0x2: // a real of 4 or 8 bytes
		switch low {
		case 2:
			if err := need(4); err != nil {
				return nil, err
			}
			return float64(math.Float32frombits(binary.BigEndian.Uint32(b[p:]))), nil
		case 3:
			if err := need(8); err != nil {
				return nil, err
			}
			return math.Float64frombits(binary.BigEndian.Uint64(b[p:])), nil
		}
		return nil, fmt.Errorf("%w: real", errBinary)
	case 0x3: // a date: seconds since 2001
		if err := need(8); err != nil {
			return nil, err
		}
		secs := math.Float64frombits(binary.BigEndian.Uint64(b[p:]))
		if math.IsNaN(secs) || math.Abs(secs) > 1e11 {
			return nil, fmt.Errorf("%w: date", errBinary)
		}
		t := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(secs * float64(time.Second)))
		return t.Format("2006-01-02T15:04:05Z"), nil
	case 0x4, 0x5, 0x6, 0x7: // data, ASCII, UTF-16, and UTF-8 text
		n, err := count()
		if err != nil {
			return nil, err
		}
		size := n
		if kind == 0x6 {
			size = 2 * n
		}
		if err := need(size); err != nil {
			return nil, err
		}
		raw := b[p : p+size]
		switch kind {
		case 0x4:
			return append([]byte(nil), raw...), nil
		case 0x6:
			u := make([]uint16, n)
			for j := range u {
				u[j] = binary.BigEndian.Uint16(raw[2*j:])
			}
			return string(utf16.Decode(u)), nil
		}
		return string(raw), nil
	case 0x8: // a UID of low+1 bytes
		if err := need(low + 1); err != nil {
			return nil, err
		}
		return UID(uintBE(b[p : p+low+1])), nil
	case 0xa, 0xc, 0xd:
		if d.open[i] {
			return nil, fmt.Errorf("%w: a collection inside itself", errBinary)
		}
		d.open[i] = true
		defer delete(d.open, i)
	}
	switch kind {
	case 0xa, 0xc: // an array, or a set
		n, err := count()
		if err != nil {
			return nil, err
		}
		r, err := refs(n)
		if err != nil {
			return nil, err
		}
		list := make([]any, n)
		for j, ref := range r {
			if list[j], err = d.object(ref, depth+1); err != nil {
				return nil, err
			}
		}
		return list, nil
	case 0xd: // a dictionary: its keys' references, then its values'
		n, err := count()
		if err != nil {
			return nil, err
		}
		r, err := refs(2 * n)
		if err != nil {
			return nil, err
		}
		m := make(map[string]any, n)
		for j := range n {
			k, err := d.object(r[j], depth+1)
			if err != nil {
				return nil, err
			}
			key, ok := k.(string)
			if !ok {
				return nil, fmt.Errorf("%w: key that isn't text", errBinary)
			}
			if m[key], err = d.object(r[n+j], depth+1); err != nil {
				return nil, err
			}
		}
		return m, nil
	}
	return nil, fmt.Errorf("%w: object type %02x", errBinary, marker)
}
