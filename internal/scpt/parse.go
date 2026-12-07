package scpt

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/trypsynth/scriptview/internal/mactext"
)

// File holds the parsed contents of a .scpt file.
type File struct {
	// dc carries the full parse tree for body reconstruction.
	dc *decompState
	// source is set for files that carry their source directly: compiled
	// JavaScript for Automation and plain-text files named .scpt.
	source string
}

// nodeRec is an internal representation of a 0x0d node record.
type nodeRec struct {
	typ byte
	// flags is the first word of the fixed header. Bit 0 marks an alternate
	// surface syntax: one-line `tell … to`, or `is in` for a contains node.
	flags uint16
	// start and end are the node's source text range (character offsets).
	start, end uint16
	children   []nodeID
}

// Parse reads a compiled script: a .scpt file, the data or resource fork
// of a classic Mac OS script, a wrapper that holds one, a JavaScript for
// Automation script, or a .scpt file that holds plain text.
func Parse(data []byte) (*File, error) {
	return ParseWith(data, Options{})
}

// Options change how ParseWith reads a script.
type Options struct {
	// Classic reads the script as one from classic Mac OS, which gets the
	// terms of classic scripting additions and apps. Parse decides this
	// from the file.
	Classic bool
	// Host is the application that runs the script, whose terms the script
	// uses without a tell block: "HyperCard" for a script in a stack.
	Host string
	// Encoding decodes the text that classic Mac OS stored in the script
	// system's encoding, instead of the encoding that the text suggests.
	Encoding *mactext.Encoding
}

// IsCompiled reports whether data looks like a compiled script: a
// compiled AppleScript, perhaps in a resource fork or a MacBinary,
// AppleSingle, or BinHex file, or a JavaScript for Automation script.
// Unlike Parse, it rejects plain text.
func IsCompiled(data []byte) bool {
	if bytes.HasPrefix(data, JXAMagic) {
		return true
	}
	if bytes.HasPrefix(data, []byte("#!")) {
		if i := bytes.IndexAny(data, "\n\r"); i >= 0 {
			data = data[i+1:]
		}
	}
	if fasdHeaderLen(data) > 0 {
		return true
	}
	s, ok := unwrapScript(data)
	return ok && fasdHeaderLen(s) > 0
}

// ParseWith parses a script like Parse, with options for a script that
// comes from inside another file.
func ParseWith(data []byte, opts Options) (*File, error) {
	if bytes.HasPrefix(data, JXAMagic) {
		src, err := parseJXA(data)
		if err != nil {
			return nil, err
		}
		return &File{source: src}, nil
	}
	if bytes.HasPrefix(data, []byte("#!")) {
		// AppleScript's loader skips a #! line before the magic.
		if i := bytes.IndexAny(data, "\n\r"); i >= 0 && fasdHeaderLen(data[i+1:]) > 0 {
			data = data[i+1:]
		}
	}
	classic := opts.Classic
	if fasdHeaderLen(data) == 0 {
		if s, ok := unwrapScript(data); ok {
			data = s // a classic resource fork, AppleDouble, MacBinary or BinHex file
			classic = true
		}
	}
	if fasdHeaderLen(data) > 0 {
		// Files copied through other systems can have junk after the trailer.
		if i := bytes.LastIndex(data, []byte{0xfa, 0xde, 0xde, 0xad}); i >= 0 {
			data = data[:i+4]
		}
	}
	hdr := fasdHeaderLen(data)
	if hdr == 0 {
		if isPlainText(data) {
			return &File{source: string(data)}, nil // uncompiled source saved as .scpt
		}
		return nil, ErrNotSCPT
	}
	if len(data) < hdr+len(Trailer) {
		return nil, ErrTruncated
	}
	body := data[hdr:]
	if n := trailerLen(data); n > 0 && n <= len(body) {
		body = body[:len(body)-n]
	}

	version := string(data[8:12])
	newVersioned := func() *builder {
		b := newBuilder()
		b.dc.legacy, b.dc.beta = version < "1.01", version < "0.98"
		b.dc.classic = classic || b.dc.legacy
		b.dc.host = opts.Host
		b.dc.enc = opts.Encoding
		return b
	}
	b := newVersioned()
	err := parseRecords(body, b)
	if err != nil && len(body) < len(data)-hdr {
		// A script whose value is one «data scpt…» blob has no trailer of
		// its own: the one at the end belongs to the blob.
		b = newVersioned()
		err = parseRecords(data[hdr:], b)
	}
	if err != nil {
		// Unknown record layout: fall back to the tolerant byte-wise scanner.
		b = newVersioned()
		scanRecords(data[hdr:], b)
	}
	return b.finish(), nil
}

// trailerLen returns the length of the "ascr … 0xFADEDEAD" trailer, which
// records its own size just before the 0xFADEDEAD marker.
func trailerLen(data []byte) int {
	if len(data) < 6 || !bytes.HasSuffix(data, []byte{0xfa, 0xde, 0xde, 0xad}) {
		return 0
	}
	return int(binary.BigEndian.Uint16(data[len(data)-6:]))
}

// builder accumulates decoded records into a File.
type builder struct {
	f  *File
	dc *decompState
}

func newBuilder() *builder {
	return &builder{
		f: &File{},
		dc: &decompState{
			nodes:      make(map[nodeID]nodeRec),
			refName:    make(map[nodeID]string),
			intByRef:   make(map[nodeID]int),
			textByID:   make(map[nodeID]string),
			paramMap:   make(map[nodeID][]nodeID),
			wraps:      make(map[nodeID][]nodeID),
			appByID:    make(map[nodeID]string),
			appCreator: make(map[string]string),
			evCode:     make(map[nodeID]string),
			realByID:   make(map[nodeID]float64),
			descByID:   make(map[nodeID]descRec),
			comments:   make(map[nodeID]string),
			osCode:     make(map[nodeID]string),
			osEnum:     make(map[nodeID]string),
			piped:      make(map[nodeID]bool),
			identKey:   make(map[nodeID]string),
			wrapType:   make(map[nodeID]byte),
			canonical:  make(map[string]string),
			objects:    make(map[nodeID]*object),
		},
	}
}

func (b *builder) finish() *File {
	dc := b.dc
	b.f.dc = dc
	return b.f
}

func (b *builder) node(id nodeID, rec nodeRec) {
	if _, exists := b.dc.nodes[id]; !exists {
		b.dc.nodeOrder = append(b.dc.nodeOrder, id)
	}
	if rec.typ == nodeOf && rec.flags&flagOldOf != 0 {
		// Old compilers set the possessive bit too, with flags 0x306, on
		// references that osadecompile prints with of.
		rec.flags &^= flagPossessive
	}
	b.dc.nodes[id] = rec
}

func (b *builder) text(id nodeID, s string) {
	b.dc.textByID[id] = s
}

func (b *builder) ident(ref nodeID, names []string) {
	// Script Editor shows every occurrence of an identifier in the spelling
	// of its first appearance; remember that spelling per lowercase name.
	if best := bestName(names); best != "" {
		if _, seen := b.dc.canonical[strings.ToLower(best)]; !seen {
			b.dc.canonical[strings.ToLower(best)] = best
		}
	}
	// A |piped| identifier is stored as its exact spelling plus an empty
	// name; ordinary ones as lowercase plus original spelling (empty when that
	// is already lowercase), so only mixed-case pipes are detectable.
	if ref < 0 && len(names) == 2 && names[1] == "" && names[0] != strings.ToLower(names[0]) {
		b.dc.piped[ref] = true
	}
	if ref < 0 && len(names) == 2 && names[1] != "" && names[0] != "" {
		if _, seen := b.dc.identKey[ref]; !seen {
			b.dc.identKey[ref] = names[0]
		}
		// Classic AppleScript folded accents into the key: élem's key is
		// elem. Script Editor prints such a name as its key, in bars.
		if strings.ToLower(names[1]) != names[0] {
			b.dc.piped[ref] = true
			if _, exists := b.dc.refName[ref]; !exists {
				b.dc.refName[ref] = names[0]
			}
		}
	}
	if ref < 0 {
		if best := bestName(names); best != "" {
			if _, exists := b.dc.refName[ref]; !exists {
				b.dc.refName[ref] = best
			}
		}
	}
}

func (b *builder) integer(ref nodeID, v int) {
	b.dc.intByRef[ref] = v
}

// osType records a 0x0a term reference: kind byte plus payload.
func (b *builder) osType(ref nodeID, kind byte, data []byte) {
	var m map[nodeID]string
	var code string
	switch {
	case (kind == osKindCode || kind == osKindCode2) && len(data) == 4:
		m, code = b.dc.osCode, fourCC(data)
	case kind == osKindConstant && len(data) == 8:
		m, code = b.dc.osCode, fourCC(data[4:])
		if _, seen := b.dc.osEnum[ref]; !seen {
			b.dc.osEnum[ref] = fourCC(data[:4])
		}
	case kind == osKindEvent && len(data) >= 8:
		m, code = b.dc.evCode, mactext.MacRoman(data[:8])
	default:
		return
	}
	if _, seen := m[ref]; !seen {
		m[ref] = code
	}
}

// blob records a 0x0f/0x12 data blob: an alias (application specifier) or an
// AEDesc literal.
func (b *builder) blob(id nodeID, kind byte, data []byte) {
	// A plain descriptor (kind 0x0d): an alias literal, a date, «data …».
	if kind == 0x0d && len(data) >= 4 {
		b.dc.descByID[id] = descRec{typ: string(data[:4]), data: data[4:]}
		return
	}
	// An application specifier: by alias, or by URL ('aprl', e.g. a SOAP
	// endpoint or a file:// URL).
	if i := bytes.Index(data, []byte("aprl")); i >= 0 && i+4 < len(data) {
		if url := printableRun(data[i+4:]); url != "" {
			name := url
			if rest, ok := strings.CutPrefix(url, "file://localhost"); ok {
				name = strings.TrimSuffix(rest[strings.LastIndex(rest, "/")+1:], ".app")
			}
			b.dc.appByID[id] = name
			return
		}
	}
	if name, ok := aliasAppName(data); ok {
		b.dc.appByID[id] = name
		b.dc.setAppCreator(name, data)
	}
}

// printableRun returns the leading run of printable ASCII in b, skipping
// any length or padding bytes before it.
func printableRun(b []byte) string {
	start := 0
	for start < len(b) && (b[start] < 0x20 || b[start] > 0x7e) {
		start++
	}
	end := start
	for end < len(b) && b[end] >= 0x20 && b[end] <= 0x7e {
		end++
	}
	return string(b[start:end])
}

// parseRecords decodes the FASD body as a strict sequence of objects (see
// objects.go) and feeds each to the builder.
func parseRecords(body []byte, b *builder) error {
	objs, err := readObjects(body)
	if err != nil {
		return err
	}
	if b.dc.enc == nil {
		b.dc.enc = legacyEncoding(legacyTexts(objs))
	}
	if b.dc.beta {
		objs = translateBeta(objs)
	}
	for _, o := range objs {
		b.dc.objects[o.ref] = o
		switch o.typ {
		case objList, objBinding, objPointerBlock:
			if len(o.refs) > 0 {
				b.dc.paramMap[o.ref] = o.refs
			}
		case objSymbol:
			if c, ok := legacySymbol(o.data, b.dc.beta); ok {
				switch c.kind {
				case osKindConstant:
					b.osType(o.ref, osKindConstant, []byte(c.enum+c.code))
				case osKindEvent:
					// The table holds the code already decoded from Mac Roman.
					if _, seen := b.dc.evCode[o.ref]; !seen {
						b.dc.evCode[o.ref] = c.code
					}
				default:
					b.osType(o.ref, osKindCode, []byte(c.code))
				}
			}
		case objFixnum:
			b.integer(o.ref, int(int16(o.size)))
		case objLong:
			if len(o.data) == 4 {
				b.integer(o.ref, int(int32(binary.BigEndian.Uint32(o.data))))
			}
		case objFloat:
			if len(o.data) == 8 {
				b.dc.realByID[o.ref] = math.Float64frombits(binary.BigEndian.Uint64(o.data))
			}
		case objString:
			if len(o.data) >= 2 {
				if tl := int(binary.BigEndian.Uint16(o.data)); 2+tl <= len(o.data) {
					b.dc.comments[o.ref] = b.dc.legacyText(o.data[2 : 2+tl])
				}
			}
		case objDataBlockRaw, objLongDataBlockRaw: // text over 64 KB uses the 32-bit length
			b.text(o.ref, decodeUTF16BE(o.data))
		case objCodeID:
			b.osType(o.ref, o.kind, o.data)
		case objUserID:
			if o.kind == identTypeMarker {
				b.ident(o.ref, b.dc.identNames(o.data))
			}
		case objDataBlock, objLongDataBlock:
			b.blob(o.ref, o.kind, o.data)
		case objCmdBlock:
			b.node(o.ref, nodeRec{typ: o.kind, flags: o.flags, start: o.start, end: o.end, children: o.refs})
		case objValueBlock, objValueBlock2:
			b.dc.wraps[o.ref] = o.refs
			b.dc.wrapType[o.ref] = o.kind
		}
	}
	return nil
}

// identNames decodes a 0x0b identifier payload: (len(2), name)… — typically a
// lowercase form followed by the original spelling.

// scanRecords is the legacy tolerant scanner: it walks the body byte by byte,
// decoding anything that looks like a known record.
func scanRecords(body []byte, b *builder) {
	r := newReader(body)
	for !r.eof() {
		op, err := r.readByte()
		if err != nil {
			break
		}
		switch op {
		case objList, objBinding:
			ref, children := collectParamRecord(r)
			if children != nil {
				b.dc.paramMap[ref] = children
			}
		case objCmdBlock:
			if id, rec := collectNodeRecord(r); rec != nil {
				b.node(id, *rec)
			}
		case objDataBlock:
			if id, name, ok := peekAppBlob(r); ok {
				b.dc.appByID[id] = name
				if n := int(binary.BigEndian.Uint16(r.data[r.pos+2:])); r.pos+4+n <= len(r.data) {
					b.dc.setAppCreator(name, r.data[r.pos+4:r.pos+4+n])
				}
			} else if id, d, ok := readDescBlob(r); ok {
				b.dc.descByID[id] = d
			}
		case objString:
			if id, text, ok := readComment(r); ok {
				b.dc.comments[id] = text
			}
		case objLong:
			if ref, v, ok := readSizedRecord(r, 4); ok && ref < 0 {
				b.integer(ref, int(int32(binary.BigEndian.Uint32(v))))
			}
		case objFloat:
			if id, v, ok := readSizedRecord(r, 8); ok && id > 0 {
				b.dc.realByID[id] = math.Float64frombits(binary.BigEndian.Uint64(v))
			}
		case objDataBlockRaw:
			if nodeID, s, _, err := readTextLiteral(r); err == nil {
				b.text(nodeID, s)
			}
		case objUserID:
			if ref, names, ok, err := readIdentRecord(r); err == nil && ok {
				b.ident(ref, names)
			}
		case objFixnum:
			if ref, v, ok, err := readIntLiteral(r); err == nil && ok {
				b.integer(ref, v)
			}
		}
	}
	b.dc.osCode, b.dc.evCode = scanOSTypeNames(body)
}

// collectParamRecord reads a 0x02 parameter-list record (opcode already consumed).
// Format: ref(2BE) + count(2BE) + count×2 child refs.
func collectParamRecord(r *reader) (nodeID, []nodeID) {
	if r.remaining() < 4 {
		return 0, nil
	}
	ref, err := r.readI16BE()
	if err != nil {
		return 0, nil
	}
	count, err := r.readU16BE()
	if err != nil {
		return ref, nil
	}
	if ref <= 0 || count == 0 || count > 20 {
		return ref, nil
	}
	if r.remaining() < int(count)*2 {
		return ref, nil
	}
	children := make([]nodeID, count)
	for i := range children {
		v, err := r.readI16BE()
		if err != nil {
			return ref, nil
		}
		children[i] = v
	}
	return ref, children
}

// collectNodeRecord reads a 0x0d node record body (opcode already consumed),
// returning its ID and structure. Returns nil rec for spurious 0x0d bytes.
func collectNodeRecord(r *reader) (nodeID, *nodeRec) {
	const maxNodeSkip = 300

	if r.remaining() < 5 {
		return 0, nil
	}

	peek := r.data[r.pos : r.pos+5]
	id := nodeID(int16(uint16(peek[0])<<8 | uint16(peek[1])))
	count := int(uint16(peek[2])<<8 | uint16(peek[3]))
	typ := peek[4]

	if id > 500 || id < -500 || count > 100 || typ < 0x20 || typ > 0x7e {
		return 0, nil
	}
	skip := 11 + count*2
	if skip > maxNodeSkip {
		return 0, nil
	}
	if r.remaining() < skip {
		return 0, nil
	}

	raw, err := r.readBytes(skip)
	if err != nil {
		return 0, nil
	}

	// Child refs start at byte 11 (after id:2, count:2, type:1, fixed:6).
	children := make([]nodeID, count)
	for i := range children {
		children[i] = nodeID(int16(uint16(raw[11+i*2])<<8 | uint16(raw[12+i*2])))
	}
	flags := uint16(raw[5])<<8 | uint16(raw[6])
	return id, &nodeRec{typ: typ, flags: flags, children: children}
}

// readTextLiteral reads the body of a 0x11 text-literal record.
// Format: node_id(2BE signed) + byte_len(2BE) + UTF-16BE string
func readTextLiteral(r *reader) (nodeID nodeID, s string, ok bool, err error) {
	nodeID, err = r.readI16BE()
	if err != nil {
		return 0, "", false, err
	}
	byteLen, err := r.readU16BE()
	if err != nil {
		return nodeID, "", false, err
	}
	if byteLen > 20000 || byteLen%2 != 0 {
		return nodeID, "", false, nil
	}
	raw, err := r.readBytes(int(byteLen))
	if err != nil {
		return nodeID, "", false, err
	}
	s = decodeUTF16BE(raw)
	if !isDisplayable(s) {
		return nodeID, s, false, nil
	}
	return nodeID, s, true, nil
}

// readIdentRecord reads the body of a 0x0b identifier record.
// Returns the raw ref (for handler detection), both name variants, and ok.
//
// Format: ref(2BE signed) + data_len(2BE) + identifier-data
func readIdentRecord(r *reader) (ref nodeID, names []string, ok bool, err error) {
	ref, err = r.readI16BE()
	if err != nil {
		return 0, nil, false, err
	}
	dataLen, err := r.readU16BE()
	if err != nil {
		return ref, nil, false, err
	}
	if ref >= 0 || dataLen == 0 || dataLen > 512 {
		return ref, nil, false, nil
	}
	readLen := int(dataLen) + 1
	if readLen > r.remaining() {
		readLen = int(dataLen)
	}
	raw, err := r.readBytes(readLen)
	if err != nil {
		return ref, nil, false, err
	}
	names = parseIdentData(raw)
	return ref, names, true, nil
}

// parseIdentData extracts identifier names from the raw data of a 0x0b record.
// The data starts with a 0x30 type marker followed by entries of (len:2BE, name:bytes).
func parseIdentData(data []byte) []string {
	if len(data) == 0 || data[0] != identTypeMarker {
		return nil
	}
	var names []string
	i := 1
	for i+1 < len(data) {
		nameLen := int(data[i])<<8 | int(data[i+1])
		i += 2
		if nameLen == 0 || i+nameLen > len(data) {
			break
		}
		name := string(data[i : i+nameLen])
		if isValidIdent(name) {
			names = append(names, name)
		}
		i += nameLen
	}
	return names
}

// readIntLiteral reads the body of a 0x03 integer-literal record.
// Format: ref(2BE signed) + value(2BE signed)
func readIntLiteral(r *reader) (ref nodeID, v int, ok bool, err error) {
	ref, err = r.readI16BE()
	if err != nil {
		return 0, 0, false, err
	}
	if ref >= 0 {
		_, err = r.readI16BE()
		return ref, 0, false, err
	}
	raw, err := r.readI16BE()
	if err != nil {
		return ref, 0, false, err
	}
	return ref, int(raw), true, nil
}

// bestName returns the most informative name from a list: prefers mixed-case
// over all-lowercase (which is the compiler-generated duplicate).
func bestName(names []string) string {
	for _, n := range names {
		if n != strings.ToLower(n) {
			return n
		}
	}
	if len(names) > 0 {
		return names[0]
	}
	return ""
}

// isValidIdent returns true if s looks like a plausible AppleScript identifier.
func isValidIdent(s string) bool {
	if len(s) == 0 || len(s) > 200 {
		return false
	}
	for _, c := range s {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

// decodeUTF16BE converts a byte slice of UTF-16 big-endian codepoints to a Go string.
func decodeUTF16BE(b []byte) string {
	if len(b)%2 != 0 {
		b = b[:len(b)-1]
	}
	u16 := make([]uint16, len(b)/2)
	for i := range u16 {
		u16[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}
	return string(utf16.Decode(u16))
}

// aliasAppName extracts the application name from blob data embedding an
// alias record ("alis"), from the alias's filename field, minus ".app".
func aliasAppName(blob []byte) (string, bool) {
	// Some specifiers hold an empty alias before the one with the name, as
	// in a script that HyperCard saved in a stack: try each.
	for off := 0; ; {
		i := bytes.Index(blob[off:], []byte("alis"))
		if i < 0 {
			return "", false
		}
		if name, ok := aliasAt(blob, off+i); ok {
			return name, true
		}
		off += i + 4
	}
}

// appTypes are the file types of classic applications: 68K and PowerPC
// applications, desk accessories, and background-only applications.
var appTypes = map[string]bool{"APPL": true, "APPC": true, "APPD": true, "appe": true, "appc": true, "dfil": true}

// setAppCreator records the creator code of the application name, from
// the first alias in blob that has one.
func (dc *decompState) setAppCreator(name string, blob []byte) {
	for off := 0; ; {
		i := bytes.Index(blob[off:], []byte("alis"))
		if i < 0 {
			return
		}
		// The file type and creator follow the 64-byte file name, the
		// file's number, and its date. Only an application's creator finds
		// it: a script saved as an applet has type APPL, but a script
		// document with Script Editor's creator, type osas, isn't one.
		fn := off + i + 4 + 4 + 50 - 4
		if fn+80 <= len(blob) && blob[fn] > 0 && blob[fn] <= 63 && aliasVersion2(blob, off+i) {
			code := string(blob[fn+76 : fn+80])
			if appTypes[string(blob[fn+72:fn+76])] && code != "\x00\x00\x00\x00" && code != "????" {
				if dc.appCreator == nil {
					dc.appCreator = map[string]string{}
				}
				dc.appCreator[name] = code
			}
			return
		}
		off += i + 4
	}
}

// aliasAt reads the application name from the alias record whose type,
// alis, is at offset i of blob.
// aliasVersion2 reports whether the "alis" at i begins a version 2 alias
// record, as every alias with a file name at the offsets read here is, and
// not a word that has "alis" in it, as "localisation" does.
func aliasVersion2(blob []byte, i int) bool {
	return i+12 <= len(blob) && binary.BigEndian.Uint16(blob[i+10:]) == 2
}

func aliasAt(blob []byte, i int) (string, bool) {
	// "alis" + length(4), then the alias record: userType(4) size(2) version(2)
	// kind(2) volumeName(str27, 28 bytes) createDate(4) fsType(2) driveType(2)
	// parentDirID(4) fileName(str63) — i.e. the filename Pascal string is at +50.
	fn := i + 4 + 4 + 50 - 4
	if fn >= len(blob) || !aliasVersion2(blob, i) {
		return "", false
	}
	l := int(blob[fn])
	if l == 0 || l > 63 || fn+1+l > len(blob) {
		return "", false
	}
	name := mactext.MacRoman(blob[fn+1 : fn+1+l])
	// The Pascal name is Mac Roman and cut to 31 bytes; the extended data
	// has the full name in UTF-16: a character count, then the characters.
	if u, ok := aliasTag(blob[i+4:], aliasTagUnicodeName); ok && len(u) >= 2 {
		if n := int(binary.BigEndian.Uint16(u)); 2+2*n <= len(u) && n > 0 {
			name = decodeUTF16BE(u[2 : 2+2*n])
		}
	}
	return name, true
}

// peekAppBlob inspects a 0x0f blob record (opcode already consumed) without
// advancing the reader. If the blob embeds an alias record ("alis"), it returns
// the application name taken from the alias's filename field, minus ".app".
func peekAppBlob(r *reader) (nodeID, string, bool) {
	if r.remaining() < 4 {
		return 0, "", false
	}
	hdr := r.data[r.pos : r.pos+4]
	id := nodeID(int16(uint16(hdr[0])<<8 | uint16(hdr[1])))
	n := int(uint16(hdr[2])<<8 | uint16(hdr[3]))
	if id <= 0 || n < 64 || r.remaining() < 4+n {
		return 0, "", false
	}
	blob := r.data[r.pos+4 : r.pos+4+n]
	i := bytes.Index(blob, []byte("alis"))
	if i < 0 {
		return 0, "", false
	}
	// "alis" + length(4), then the alias record: userType(4) size(2) version(2)
	// kind(2) volumeName(str27, 28 bytes) createDate(4) fsType(2) driveType(2)
	// parentDirID(4) fileName(str63) — i.e. the filename Pascal string is at +50.
	fn := i + 4 + 4 + 50 - 4
	if fn >= len(blob) || !aliasVersion2(blob, i) {
		return 0, "", false
	}
	l := int(blob[fn])
	if l == 0 || l > 63 || fn+1+l > len(blob) {
		return 0, "", false
	}
	name := string(blob[fn+1 : fn+1+l])
	return id, strings.TrimSuffix(name, ".app"), true
}

// readSizedRecord reads ref(2) + len(2) + data when len equals want; otherwise
// it consumes nothing so the scanner can resync byte-wise.
func readSizedRecord(r *reader, want int) (nodeID, []byte, bool) {
	if r.remaining() < 4+want {
		return 0, nil, false
	}
	hdr := r.data[r.pos : r.pos+4]
	if int(uint16(hdr[2])<<8|uint16(hdr[3])) != want {
		return 0, nil, false
	}
	ref := nodeID(int16(uint16(hdr[0])<<8 | uint16(hdr[1])))
	r.pos += 4
	data, _ := r.readBytes(want)
	return ref, data, true
}

// descRec is an AEDesc literal (date, «data …») stored in a 0x0f blob.
type descRec struct {
	typ  string
	data []byte
}

// readDescBlob reads a 0x0f blob holding an AEDesc:
// id(2) len(2) kind(1)=0x0d type(4) data(len-4).
func readDescBlob(r *reader) (nodeID, descRec, bool) {
	if r.remaining() < 9 {
		return 0, descRec{}, false
	}
	b := r.data[r.pos:]
	id := nodeID(int16(uint16(b[0])<<8 | uint16(b[1])))
	n := int(uint16(b[2])<<8 | uint16(b[3]))
	if id <= 0 || n < 4 || b[4] != 0x0d || r.remaining() < 5+n || !isFourCC(b[5:9]) {
		return 0, descRec{}, false
	}
	d := descRec{typ: string(b[5:9]), data: b[9 : 5+n]}
	r.pos += 5 + n
	return id, d, true
}

// readComment reads a 0x0c source-comment record:
// id(2) len(2) textLen(2) text(textLen, Mac Roman/ASCII) trailer(4).
// It consumes nothing unless the lengths are self-consistent.
func readComment(r *reader) (nodeID, string, bool) {
	if r.remaining() < 6 {
		return 0, "", false
	}
	b := r.data[r.pos:]
	id := nodeID(int16(uint16(b[0])<<8 | uint16(b[1])))
	n := int(uint16(b[2])<<8 | uint16(b[3]))
	tl := int(uint16(b[4])<<8 | uint16(b[5]))
	if id <= 0 || n != 2+tl+4 || r.remaining() < 4+n {
		return 0, "", false
	}
	text := string(b[6 : 6+tl])
	r.pos += 4 + n
	return id, text, true
}

// legacyTexts returns the byte strings that classic Mac OS stored in the
// script system's encoding: Mac Roman strings and identifier names.
func legacyTexts(objs []*object) [][]byte {
	var out [][]byte
	for _, o := range objs {
		switch {
		case o.typ == objString && len(o.data) >= 2:
			if n := int(binary.BigEndian.Uint16(o.data)); 2+n <= len(o.data) {
				out = append(out, o.data[2:2+n])
			}
		case o.typ == objUserID && o.kind == identTypeMarker:
			for i := 0; i+2 <= len(o.data); {
				n := int(binary.BigEndian.Uint16(o.data[i:]))
				i += 2
				if i+n > len(o.data) {
					break
				}
				if raw := o.data[i : i+n]; !utf8.Valid(raw) {
					out = append(out, raw)
				}
				i += n
			}
		}
	}
	return out
}

// RunOnly reports whether the script was saved run-only: it carries bytecode
// but no syntax tree.
func (f *File) RunOnly() bool {
	dc := f.dc
	if dc == nil || dc.objects == nil {
		return false
	}
	// The root's second item is the syntax tree; run-only scripts have none.
	// (Script objects inside closures can still carry fragments of one.)
	root, ok := dc.objects[0]
	if !ok || len(root.refs) < 2 {
		return false
	}
	tree, ok := dc.objects[root.refs[1]]
	return ok && tree.typ == objSymbol
}
