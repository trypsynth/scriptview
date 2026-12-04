package lzfse

import (
	"encoding/binary"
	"fmt"
)

// decodeLZVN decodes an LZVN block, src, which makes raw bytes, and
// appends them to dst.
//
// LZVN is a series of opcodes. Most copy L literal bytes that follow the
// opcode, then M bytes from D bytes back in the output; the opcode's
// kind says how many bits each of L, M, and D takes. The kinds, by the
// opcode's bits:
//
//   - sml_d, LLMMMDDD and a byte of D: L up to 3, M 3 to 10, D up to 2047.
//   - med_d, 101LLMMM and two bytes, the low 2 bits more of M, then D in
//     14 bits: M 3 to 34.
//   - lrg_d, LLMMM111 and two bytes of D.
//   - pre_d, LLMMM110: D is the previous distance.
//   - sml_l, 1110LLLL, and lrg_l, 11100000 and a byte of L - 16: literals
//     only.
//   - sml_m, 1111MMMM, and lrg_m, 11110000 and a byte of M - 16: a match
//     at the previous distance only.
//   - 00000110 ends the stream, and 00001110 and 00010110 do nothing.
//
// The other opcodes are undefined.
func decodeLZVN(dst, src []byte, raw int) ([]byte, error) {
	start := len(dst)
	d := 0
	bad := func(what string) ([]byte, error) {
		return nil, fmt.Errorf("%w: lzvn %s at %d", ErrCorrupt, what, len(src))
	}
	for len(src) > 0 {
		op := src[0]
		var l, m, n int // literals, match, opcode length
		switch {
		case op == 0x06: // end of stream
			if len(dst)-start != raw {
				return bad("size")
			}
			return dst, nil
		case op == 0x0e || op == 0x16: // nop
			src = src[1:]
			continue
		case op >= 0xe0 && op < 0xf0: // literals only
			n, l = 1, int(op&0xf)
			if op == 0xe0 {
				if len(src) < 2 {
					return bad("truncated")
				}
				n, l = 2, int(src[1])+16
			}
		case op >= 0xf0: // match only, at the previous distance
			n, m = 1, int(op&0xf)
			if op == 0xf0 {
				if len(src) < 2 {
					return bad("truncated")
				}
				n, m = 2, int(src[1])+16
			}
		case op >= 0xa0 && op < 0xc0: // med_d
			if len(src) < 3 {
				return bad("truncated")
			}
			w := int(binary.LittleEndian.Uint16(src[1:]))
			n, l = 3, int(op>>3&3)
			m = (int(op&7)<<2 | w&3) + 3
			d = w >> 2
		case op&0xf0 == 0x70 || op&0xf0 == 0xd0 || op&7 == 6 && op < 0x40:
			return bad(fmt.Sprintf("opcode %02x", op))
		case op&7 == 6: // pre_d
			n, l, m = 1, int(op>>6), int(op>>3&7)+3
		case op&7 == 7: // lrg_d
			if len(src) < 3 {
				return bad("truncated")
			}
			n, l, m = 3, int(op>>6), int(op>>3&7)+3
			d = int(binary.LittleEndian.Uint16(src[1:]))
		default: // sml_d
			if len(src) < 2 {
				return bad("truncated")
			}
			n, l, m = 2, int(op>>6), int(op>>3&7)+3
			d = int(op&7)<<8 | int(src[1])
		}
		if n+l > len(src) {
			return bad("truncated")
		}
		if len(dst)-start+l+m > raw {
			return bad("overrun")
		}
		dst = append(dst, src[n:n+l]...)
		src = src[n+l:]
		if m > 0 {
			if d <= 0 || d > len(dst) {
				return bad("distance")
			}
			for range m {
				dst = append(dst, dst[len(dst)-d])
			}
		}
	}
	return bad("truncated")
}
