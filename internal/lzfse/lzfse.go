// Package lzfse decompresses LZFSE, Apple's compression format, and LZVN,
// the simpler format that LZFSE streams also use for small blocks. macOS
// compresses Apple Archives, signed shortcuts, and disk images with them.
//
// It follows the format of Apple's open-source reference decoder
// (github.com/lzfse/lzfse). A stream is a series of blocks, each starting
// with a four-byte magic number:
//
//   - bvx$ ends the stream.
//   - bvx- holds raw bytes: its size, then the bytes.
//   - bvxn holds LZVN: the sizes of its output and input, then the input.
//   - bvx1 and bvx2 hold LZFSE: a header with the sizes and the tables of
//     its four entropy coders, then the literals and the matches. In bvx2
//     the header is packed, with its frequency tables coded.
package lzfse

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
)

// ErrCorrupt reports a stream that doesn't decode.
var ErrCorrupt = errors.New("lzfse: corrupt input")

const (
	magicEnd   = 0x24787662 // bvx$
	magicRaw   = 0x2d787662 // bvx-
	magicV1    = 0x31787662 // bvx1
	magicV2    = 0x32787662 // bvx2
	magicLZVN  = 0x6e787662 // bvxn
	maxLiteral = 4 * 10000  // literals in a block: 4 × LZFSE_MATCHES_PER_BLOCK
)

// IsLZFSE reports whether data starts with a block of an LZFSE stream.
func IsLZFSE(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	switch binary.LittleEndian.Uint32(data) {
	case magicEnd, magicRaw, magicV1, magicV2, magicLZVN:
		return true
	}
	return false
}

// Decode decompresses an LZFSE stream. limit caps the size of the output,
// so that a corrupt or hostile stream can't use up memory; 0 means no
// limit.
func Decode(src []byte, limit int) ([]byte, error) {
	var dst []byte
	for {
		if len(src) < 4 {
			return nil, fmt.Errorf("%w: no end-of-stream block", ErrCorrupt)
		}
		magic := binary.LittleEndian.Uint32(src)
		var err error
		switch magic {
		case magicEnd:
			return dst, nil
		case magicRaw:
			if len(src) < 8 {
				return nil, ErrCorrupt
			}
			n := int(binary.LittleEndian.Uint32(src[4:]))
			if n > len(src)-8 {
				return nil, ErrCorrupt
			}
			if limit > 0 && len(dst)+n > limit {
				return nil, errTooBig
			}
			dst = append(dst, src[8:8+n]...)
			src = src[8+n:]
		case magicLZVN:
			if len(src) < 12 {
				return nil, ErrCorrupt
			}
			raw := int(binary.LittleEndian.Uint32(src[4:]))
			payload := int(binary.LittleEndian.Uint32(src[8:]))
			if payload > len(src)-12 {
				return nil, ErrCorrupt
			}
			if limit > 0 && len(dst)+raw > limit {
				return nil, errTooBig
			}
			if dst, err = decodeLZVN(dst, src[12:12+payload], raw); err != nil {
				return nil, err
			}
			src = src[12+payload:]
		case magicV1, magicV2:
			var h header
			var size int
			if magic == magicV2 {
				size, err = h.readV2(src)
			} else {
				size, err = h.readV1(src)
			}
			if err != nil {
				return nil, err
			}
			if limit > 0 && len(dst)+h.rawBytes > limit {
				return nil, errTooBig
			}
			end := size + h.literalPayload + h.lmdPayload
			if end > len(src) || end < size {
				return nil, ErrCorrupt
			}
			if dst, err = h.decode(dst, src[size:end]); err != nil {
				return nil, err
			}
			src = src[end:]
		default:
			return nil, fmt.Errorf("%w: unknown block %08x", ErrCorrupt, magic)
		}
	}
}

var errTooBig = errors.New("lzfse: output larger than the limit")

// Symbols and states of the four entropy coders: literal lengths (L),
// match lengths (M), match distances (D), and literal bytes.
const (
	lSymbols, mSymbols, dSymbols, litSymbols = 20, 20, 64, 256
	lStates, mStates, dStates, litStates     = 64, 64, 256, 1024
	nFreqs                                   = lSymbols + mSymbols + dSymbols + litSymbols
)

// Each L, M, or D symbol stands for a base value and a number of extra
// bits, which follow it in the stream and are added to the base.
var (
	lExtraBits = [lSymbols]uint8{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 3, 5, 8}
	lBaseValue = [lSymbols]int32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 20, 28, 60}
	mExtraBits = [mSymbols]uint8{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3, 5, 8, 11}
	mBaseValue = [mSymbols]int32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 24, 56, 312}
	dExtraBits = [dSymbols]uint8{
		0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3,
		4, 4, 4, 4, 5, 5, 5, 5, 6, 6, 6, 6, 7, 7, 7, 7,
		8, 8, 8, 8, 9, 9, 9, 9, 10, 10, 10, 10, 11, 11, 11, 11,
		12, 12, 12, 12, 13, 13, 13, 13, 14, 14, 14, 14, 15, 15, 15, 15}
	dBaseValue = [dSymbols]int32{
		0, 1, 2, 3, 4, 6, 8, 10, 12, 16,
		20, 24, 28, 36, 44, 52, 60, 76, 92, 108,
		124, 156, 188, 220, 252, 316, 380, 444, 508, 636,
		764, 892, 1020, 1276, 1532, 1788, 2044, 2556, 3068, 3580,
		4092, 5116, 6140, 7164, 8188, 10236, 12284, 14332, 16380, 20476,
		24572, 28668, 32764, 40956, 49148, 57340, 65532, 81916, 98300, 114684,
		131068, 163836, 196604, 229372}
)

// header is an LZFSE block's header, in its unpacked (v1) form.
type header struct {
	rawBytes       int
	literals       int // literal bytes, a multiple of 4
	matches        int
	literalPayload int
	lmdPayload     int
	literalBits    int // the final bit count of each stream, from -7 to 0
	lmdBits        int
	literalState   [4]int
	lState         int
	mState         int
	dState         int
	freq           [nFreqs]uint16 // L, M, D, then literal frequencies
}

// readV1 reads a bvx1 header, which stores every field in full, and
// returns its size.
func (h *header) readV1(src []byte) (int, error) {
	const size = 772 // the C struct, padded to a multiple of 4
	if len(src) < size {
		return 0, ErrCorrupt
	}
	u32 := func(off int) int { return int(binary.LittleEndian.Uint32(src[off:])) }
	u16 := func(off int) int { return int(binary.LittleEndian.Uint16(src[off:])) }
	h.rawBytes = u32(4)
	h.literals = u32(12)
	h.matches = u32(16)
	h.literalPayload = u32(20)
	h.lmdPayload = u32(24)
	h.literalBits = int(int32(binary.LittleEndian.Uint32(src[28:])))
	for i := range h.literalState {
		h.literalState[i] = u16(32 + 2*i)
	}
	h.lmdBits = int(int32(binary.LittleEndian.Uint32(src[40:])))
	h.lState, h.mState, h.dState = u16(44), u16(46), u16(48)
	for i := range h.freq {
		h.freq[i] = uint16(u16(50 + 2*i))
	}
	return size, h.check()
}

// readV2 reads a bvx2 header, whose fields are packed into three 64-bit
// words, and whose frequency tables follow with a variable-length code.
// It returns the header's size.
func (h *header) readV2(src []byte) (int, error) {
	if len(src) < 32 {
		return 0, ErrCorrupt
	}
	v0 := binary.LittleEndian.Uint64(src[8:])
	v1 := binary.LittleEndian.Uint64(src[16:])
	v2 := binary.LittleEndian.Uint64(src[24:])
	field := func(v uint64, off, n int) int { return int(v >> off & (1<<n - 1)) }
	h.rawBytes = int(binary.LittleEndian.Uint32(src[4:]))
	h.literals = field(v0, 0, 20)
	h.literalPayload = field(v0, 20, 20)
	h.matches = field(v0, 40, 20)
	h.literalBits = field(v0, 60, 3) - 7
	for i := range h.literalState {
		h.literalState[i] = field(v1, 10*i, 10)
	}
	h.lmdPayload = field(v1, 40, 20)
	h.lmdBits = field(v1, 60, 3) - 7
	size := field(v2, 0, 32)
	h.lState = field(v2, 32, 10)
	h.mState = field(v2, 42, 10)
	h.dState = field(v2, 52, 10)
	if size < 32 || size > len(src) {
		return 0, ErrCorrupt
	}
	// The frequencies: each a code of 2 to 14 bits, read from the low
	// bits up. An empty table means no frequencies.
	in := src[32:size]
	var accum uint32
	nbits := 0
	if len(in) > 0 {
		for i := range h.freq {
			for len(in) > 0 && nbits+8 <= 32 {
				accum |= uint32(in[0]) << nbits
				nbits += 8
				in = in[1:]
			}
			v, n := freqValue(accum)
			if n > nbits {
				return 0, ErrCorrupt
			}
			h.freq[i] = v
			accum >>= n
			nbits -= n
		}
		if nbits >= 8 || len(in) != 0 {
			return 0, ErrCorrupt
		}
	}
	return size, h.check()
}

// freqValue decodes a frequency from the low bits of bits, and returns it
// with the number of bits it takes.
func freqValue(bits uint32) (uint16, int) {
	nbitsTable := [32]int{
		2, 3, 2, 5, 2, 3, 2, 8, 2, 3, 2, 5, 2, 3, 2, 14,
		2, 3, 2, 5, 2, 3, 2, 8, 2, 3, 2, 5, 2, 3, 2, 14}
	valueTable := [32]uint16{
		0, 2, 1, 4, 0, 3, 1, 0, 0, 2, 1, 5, 0, 3, 1, 0,
		0, 2, 1, 6, 0, 3, 1, 0, 0, 2, 1, 7, 0, 3, 1, 0}
	b := bits & 31
	n := nbitsTable[b]
	switch n {
	case 8:
		return uint16(8 + bits>>4&0xf), n
	case 14:
		return uint16(24 + bits>>4&0x3ff), n
	}
	return valueTable[b], n
}

// check rejects a header that the decoder can't use safely.
func (h *header) check() error {
	ok := h.literals <= maxLiteral && h.literals%4 == 0 &&
		h.literalBits <= 0 && h.literalBits >= -7 && h.lmdBits <= 0 && h.lmdBits >= -7 &&
		h.lState < lStates && h.mState < mStates && h.dState < dStates
	for _, s := range h.literalState {
		ok = ok && s < litStates
	}
	sum := func(f []uint16) int {
		n := 0
		for _, x := range f {
			n += int(x)
		}
		return n
	}
	ok = ok && sum(h.freq[:lSymbols]) <= lStates &&
		sum(h.freq[lSymbols:lSymbols+mSymbols]) <= mStates &&
		sum(h.freq[lSymbols+mSymbols:lSymbols+mSymbols+dSymbols]) <= dStates &&
		sum(h.freq[lSymbols+mSymbols+dSymbols:]) <= litStates
	if !ok {
		return fmt.Errorf("%w: bad block header", ErrCorrupt)
	}
	return nil
}

// decode decodes the block's payload, src, and appends its output to dst.
func (h *header) decode(dst, src []byte) ([]byte, error) {
	lFreq := h.freq[:lSymbols]
	mFreq := h.freq[lSymbols : lSymbols+mSymbols]
	dFreq := h.freq[lSymbols+mSymbols : lSymbols+mSymbols+dSymbols]
	litFreq := h.freq[lSymbols+mSymbols+dSymbols:]

	// The literals: four interleaved streams with one table, read
	// backward from the end of their payload.
	litTable := symbolTable(litStates, litFreq)
	in, err := newBitReader(src[:h.literalPayload], h.literalBits)
	if err != nil {
		return nil, err
	}
	literals := make([]byte, h.literals)
	state := h.literalState
	for i := 0; i < h.literals; i += 4 {
		in.fill()
		for j := range 4 {
			e := litTable[state[j]]
			state[j] = int(e.delta) + int(in.pull(int(e.k)))
			if state[j] < 0 || state[j] >= litStates {
				return nil, fmt.Errorf("%w: bad state", ErrCorrupt)
			}
			literals[i+j] = e.symbol
		}
	}

	// The matches: L literals, then M bytes from D bytes back. A D of 0
	// repeats the last distance.
	lTable := valueTable(lStates, lFreq, lExtraBits[:], lBaseValue[:])
	mTable := valueTable(mStates, mFreq, mExtraBits[:], mBaseValue[:])
	dTable := valueTable(dStates, dFreq, dExtraBits[:], dBaseValue[:])
	in, err = newBitReader(src[h.literalPayload:], h.lmdBits)
	if err != nil {
		return nil, err
	}
	ls, ms, ds := h.lState, h.mState, h.dState
	d := -1
	start := len(dst)
	for range h.matches {
		in.fill()
		l := in.value(&ls, lTable)
		m := in.value(&ms, mTable)
		if nd := in.value(&ds, dTable); nd != 0 {
			d = nd
		}
		if ls < 0 || ls >= lStates || ms < 0 || ms >= mStates || ds < 0 || ds >= dStates {
			return nil, fmt.Errorf("%w: bad state", ErrCorrupt)
		}
		if l > len(literals) {
			return nil, fmt.Errorf("%w: literals overrun", ErrCorrupt)
		}
		dst = append(dst, literals[:l]...)
		literals = literals[l:]
		if d <= 0 || d > len(dst) || len(dst)-start+m > h.rawBytes {
			return nil, fmt.Errorf("%w: bad match", ErrCorrupt)
		}
		for range m { // byte by byte, since a match can overlap itself
			dst = append(dst, dst[len(dst)-d])
		}
	}
	if len(dst)-start != h.rawBytes {
		return nil, fmt.Errorf("%w: block size", ErrCorrupt)
	}
	return dst, nil
}

// bitReader reads an FSE stream backward: from the end of its buffer
// toward the start, taking the high bits of each byte first.
type bitReader struct {
	buf   []byte // the bytes not yet read; the next one is the last
	accum uint64
	nbits int
}

// newBitReader starts reading buf, whose last 8 bytes (7 when nbits is 0)
// hold the first bits, less the -nbits bits of padding that the encoder
// left at the end.
func newBitReader(buf []byte, nbits int) (*bitReader, error) {
	r := &bitReader{}
	n := 8
	if nbits == 0 {
		n = 7
	}
	if len(buf) < n {
		return nil, ErrCorrupt
	}
	for i := n - 1; i >= 0; i-- {
		r.accum = r.accum<<8 | uint64(buf[len(buf)-n+i])
	}
	r.buf = buf[:len(buf)-n]
	r.nbits = nbits + 8*n
	if r.nbits < 56 || r.nbits >= 64 || r.accum>>r.nbits != 0 {
		return nil, ErrCorrupt
	}
	return r, nil
}

// fill reads whole bytes until the accumulator holds 56 to 63 bits. At
// the start of the buffer it reads zeros: the reference decoder reads on
// into the bytes before the stream there, whose bits a valid stream never
// uses.
func (r *bitReader) fill() {
	n := (63 - r.nbits) / 8
	// The new bytes are a little-endian number: the last is the highest.
	for i := n - 1; i >= 0; i-- {
		var b byte
		if j := len(r.buf) - n + i; j >= 0 {
			b = r.buf[j]
		}
		r.accum = r.accum<<8 | uint64(b)
	}
	r.nbits += 8 * n
	r.buf = r.buf[:max(0, len(r.buf)-n)]
}

// pull takes the next n bits.
func (r *bitReader) pull(n int) uint64 {
	r.nbits -= n
	v := r.accum >> r.nbits
	r.accum &= 1<<r.nbits - 1
	return v
}

// value decodes an L, M, or D value and moves to the next state.
func (r *bitReader) value(state *int, t []valueEntry) int {
	e := t[*state]
	b := r.pull(int(e.totalBits))
	*state = int(e.delta) + int(b>>e.valueBits)
	return int(e.base) + int(b&(1<<e.valueBits-1))
}

// symbolEntry is a state of the literal decoder: the byte it stands for,
// and how to reach the next state: k bits plus delta.
type symbolEntry struct {
	k      int8
	symbol uint8
	delta  int16
}

// valueEntry is a state of an L, M, or D decoder.
type valueEntry struct {
	totalBits uint8 // the state's bits and the value's extra bits
	valueBits uint8
	delta     int16
	base      int32
}

// spread gives each symbol a run of states, as many as its frequency, in
// order, and calls f for each state: its index, its symbol, the number of
// bits it reads, and the base of the next state.
func spread(nstates int, freq []uint16, f func(t, sym, k, delta int)) {
	t := 0
	nclz := bits.LeadingZeros32(uint32(nstates))
	for sym, fr := range freq {
		freq := int(fr)
		if freq == 0 {
			continue
		}
		k := bits.LeadingZeros32(uint32(freq)) - nclz
		j0 := (2*nstates)>>k - freq
		for j := 0; j < freq && t < nstates; j++ {
			if j < j0 {
				f(t, sym, k, (freq+j)<<k-nstates)
			} else {
				f(t, sym, k-1, (j-j0)<<(k-1))
			}
			t++
		}
	}
}

func symbolTable(nstates int, freq []uint16) []symbolEntry {
	t := make([]symbolEntry, nstates)
	spread(nstates, freq, func(i, sym, k, delta int) {
		t[i] = symbolEntry{k: int8(k), symbol: uint8(sym), delta: int16(delta)}
	})
	return t
}

func valueTable(nstates int, freq []uint16, extra []uint8, base []int32) []valueEntry {
	t := make([]valueEntry, nstates)
	spread(nstates, freq, func(i, sym, k, delta int) {
		t[i] = valueEntry{totalBits: uint8(k) + extra[sym], valueBits: extra[sym], delta: int16(delta), base: base[sym]}
	})
	return t
}
