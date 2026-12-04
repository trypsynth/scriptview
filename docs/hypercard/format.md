# Stack format

This page describes a HyperCard stack file as scriptview reads it. Apple never published the format. The description comes from reading stacks, checked against two earlier readings of the format:

- Rebecca Bettencourt's format notes (`HC_FILE_FORMAT_2010.TXT`, kreativekorp.com), based on Tyler Vano's work.
- Uli Kusterer's [stackimport](https://github.com/uliwitness/stackimport), which reads the same format, including the pictures that scriptview skips. It handles only HyperCard 2.x.

The rules started from 29 stacks on Apple's 1993 and 1994 discs, among them HyperCard's own Home stack and Apple's AppleScript developer tools. scriptview is now tested on 38,879 stacks from software CDs and archives. See [Testing the classic formats](../classic-testing.md). 12 stacks that came with text listings of their scripts show how HyperCard indents: see [Scripts and indentation](#scripts-and-indentation).

All numbers are big-endian, except in HyperCard IIGS stacks. Text is Mac Roman, with a carriage return at the end of each line.

## Blocks

A stack file is a chain of blocks with nothing between them. Each block starts with a 16-byte header:

- 4 bytes: the block's size, header included.
- 4 bytes: the block's type, four characters such as `CARD`.
- 4 bytes: the block's ID, a signed number. Blocks refer to each other by type and ID.
- 4 bytes: unused in HyperCard 2.x. HyperCard 1.x puts a field here that 2.x moved later, which shifts the rest of a background's or card's header. See [HyperCard 1.x](#hypercard-1x).

The first block is always `STAK`, and the last is `TAIL`. Each block starts at a multiple of 32 bytes, in every format, and the blocks follow each other with no gaps. In 7 stacks of the test set, all with 17 cards, a `MAST` block's size has bit 30 set, as `0x40000400`, so scriptview ignores the top two bits of a size.

Some stacks are damaged partway through, by a bad copy or a truncated download: a block's size runs past the end of the file, or a run of zeros or text sits where a block should start. scriptview then looks for the next block at each multiple of 32 bytes, and takes one only if it has a known type and its size fits. Past damage, a block with the same type and ID as one before it is left out. With this and the mask on sizes, the card counts of 23 more stacks in the test set match their headers. Most of the damaged stacks that still don't match are truncated, and have lost their last cards.

The 29 stacks hold the following types. scriptview reads only `STAK`, `LIST`, `PAGE`, `BKGD`, and `CARD`. The roles of the others come from other readers of the format, such as stackimport, not from scriptview's own reading.

- `STAK`: the stack itself, with its settings and script.
- `MAST`: an index from block IDs to file offsets.
- `LIST` and `PAGE`: the order of the cards.
- `BKGD`: a background.
- `CARD`: a card.
- `BMAP`: a card's or background's picture.
- `STBL` and `FTBL`: the text styles and the fonts that field text uses.
- `PRNT`, `PRST`, and `PRFT`: print settings and report templates.
- `FREE`: unused space.

## The stack block

The `STAK` block's fields come at fixed offsets from the start of the block:

- At 16: the format version. 10 is HyperCard 2.x. The 1.x stacks have 8.
- At 36: the number of backgrounds.
- At 40: the ID of the first background.
- At 44: the number of cards.
- At 48: the ID of the first card.
- At 52: the ID of the `LIST` block.

The stack script starts at offset 1536, as a string that ends with a NUL byte.

## Card order

The cards' order in the file isn't their order in the stack. The `LIST` block gives the order through a set of `PAGE` blocks:

- At 16: the number of pages.
- At 28: the size of each card entry in a page, 2 bytes.
- From 48: one 6-byte item for each page, the page's ID and the number of cards on it.

A `PAGE` block lists its cards from offset 24, one entry each. An entry starts with the card's ID. The rest of the entry holds data that speeds up `find`, which scriptview doesn't need. Its size varies from stack to stack: the 29 stacks have entries from 12 to 132 bytes long.

## Backgrounds and cards

Backgrounds and cards have the same layout after a short header. A background's header holds:

- At 16: the ID of its picture, a `BMAP` block, or 0 for none.
- At 20: flags, 2 bytes.
- At 24: the number of cards that use the background.
- At 28 and 32: the IDs of the next and previous backgrounds. The backgrounds form a ring, starting from the one the stack block names.

A card's header holds:

- At 16: the ID of its picture.
- At 20: flags, 2 bytes.
- At 32: the ID of the `PAGE` block that lists the card.
- At 36: the ID of its background.

Then both continue, at 36 in a background and at 40 in a card:

- The number of parts, 2 bytes.
- The ID that the next new part will get, 2 bytes.
- The size of the part list, 4 bytes.
- The number of field text entries, 2 bytes.
- The size of the field text list, 4 bytes.
- The part list.
- The field text list.
- The name, as a string that ends with a NUL byte.
- The script, the same way.

### Parts

A part is a button or a field. Each part record holds:

- At 0: the record's size, 2 bytes.
- At 2: the part's ID, 2 bytes. IDs are unique within a card or background, not within the stack.
- At 4: the kind, 1 byte: 1 for a button, 2 for a field.
- From 5: flags, the part's rectangle, and its text style.
- At 30: the name, as a string that ends with a NUL byte.
- After the name and one pad byte: the script, the same way.

### Field text

A field's text lives with the card it's on, not with the field. Each entry in a card's field text list holds:

- The part's ID, 2 bytes, signed. A negative ID is one of the card's own parts. A positive ID is a part of the card's background: the text that a background field shows on this card.
- The length of what follows, 2 bytes.
- The text. It starts with a 0 byte for plain text. For styled text, it starts with a style table whose 2-byte length has the high bit set: the length without that bit includes the 2 bytes themselves, and each 4-byte run gives an offset in the text and a style ID from the `STBL` block. The style table can keep stale runs after an edit, which start past the end of the text or before the run they follow.

Entries are padded to an even length. A background's own field text list holds the text of background fields that show the same text on every card.

Buttons have entries too. A card part's entry is the button's text. A background button's entry on a card isn't text: it's `1` when the button is highlighted on that card, for buttons that don't share their highlight across cards.

### Fonts and styles

A part record holds its text font's ID, 2 bytes, at 24. The `STBL` block lists the text styles: from offset 16, their number, 4 bytes, and from 24, 24 bytes for each style, with its ID, 4 bytes, at 0, and its font's ID, 2 bytes, at 12, or -1 for the field's own font. The `FTBL` block names the fonts.

scriptview decodes each run of field text in its font's encoding, so a run in Osaka reads as Japanese in an English stack. See [Text encodings](../text-encodings.md).

## Scripts in other languages

From HyperCard 2.2 on, an object's script can be in another OSA language, such as AppleScript. 77 of the 4,651 stacks in the test set have such scripts, 376 in all. The script field then starts with a NUL byte, followed by a 32-byte header:

- 4 bytes: `WOSA`.
- 4 bytes: the header's length, 32.
- 4 bytes: the length of the data after the header.
- 4 bytes: the scripting component, `ascr` for AppleScript.
- 4 bytes: the storage type: `scpt` for a compiled script, or a text type, such as `TEXT`, for source that wasn't compiled.
- The rest is padding.

A compiled script is an ordinary compiled AppleScript, from `FasdUAS` to `FADEDEAD`, so scriptview decompiles it. It reads it as a classic Mac OS script, with HyperCard's terms in scope without a `tell` block, because HyperCard runs it: `on mouseUp` is HyperCard's `«event WMSGMUP »`, and `answer` is `«event WILDansr»`. HyperCard's AppleScript dictionary comes from HyperCard 2.2. A standalone application built with it, Contents Catalog 2.0 on Apple's May 1994 Developer CD, carries the dictionary in its resource fork.

## Protected stacks

A stack with private access needs a password to open. Bit `0x2000` of the 16-bit flags word at offset 76 of the `STAK` block marks it. In such a stack, HyperCard scrambles the `STAK` block's header from offset 36 on: the numbers of backgrounds and cards, and the IDs of the first background, the first card, and the `LIST` block. The rest of the file isn't scrambled. scriptview reads the backgrounds and cards in file order when the header doesn't lead to them. Of the 11 protected stacks in the test set, the 10 that have scripts print them.

The sum of the first 1,536 bytes of the `STAK` block, read as big-endian 32-bit words, is 0 in an ordinary stack, and not in a protected one.

## Other stack formats

These files also start with a `STAK` block:

- HyperCard IIGS, the Apple IIGS version. See [HyperCard IIGS](#hypercard-iigs).
- Plus, a cross-platform HyperCard clone, writes the format version `0x80000008`. Plus stacks read like HyperCard 2.x stacks. Plus stores its scripts already indented, which scriptview replaces with its own indentation.

## Standalones

HyperCard 2.3 and later can save a stack as a standalone application. A 68k standalone's data fork is the stack itself. A PowerPC standalone's data fork starts with the application's code, and the stack follows it:

| Offset | Size | Value |
| --- | --- | --- |
| 0 | 4 | `HCSA` |
| 4 | 4 | the code's architecture: `pwpc` |
| 8 | 4 | the code's format: `peff` |
| 12 | 4 | 0 |
| 16 | 4 | the stack's offset |
| 20 | 4 | the code's length |
| 32 | the code's length | the code, a PEF container that starts with `Joy!peff` |

The stack runs from its offset to the end of the data fork. This comes from one standalone, PENTUS, in HyperCard Online, so it's an inference. scriptview reads the stack from its offset.

## Text encoding

Text is Mac Roman, unless the stack is in another script system, such as Japanese. The system font, Chicago, draws four control characters as symbols, which scriptview prints as Unicode: `0x11` as ⌘, `0x12` as ✓, `0x13` as ◆, and `0x14` as the Apple logo, U+F8FF. Like compiled AppleScript, a stack doesn't record its encoding. scriptview tells from its text, and from the fonts in its `FTBL` block: from offset 16, the number of fonts, 4 bytes, and from 24, each font's ID, 2 bytes, and name, as a string that ends with a NUL byte, padded to an even length. See [Text encodings](../text-encodings.md).

## HyperCard 1.x

HyperCard 1.x stacks use the same blocks with three differences:

- A background's or card's header has its picture ID at 12, where 2.x has an unused field, so every later field comes 4 bytes earlier than in 2.x.
- The `LIST` block's page count and entry size, and the start of each page's entries, also come 4 bytes earlier.
- Field text has no length and no styles. Each entry is the part's ID, then the text, ending with a NUL byte.

## HyperCard IIGS

HyperCard IIGS, the Apple IIGS version, writes the format version 5, and stores every number little-endian. scriptview reads all 724 IIGS stacks in a second, larger test set, which hold 36,930 scripts. Their card counts match their headers, apart from one truncated file and two private-access stacks, whose headers are scrambled as on the Mac. Its layout starts from HyperCard 1.x's, with these differences:

- The stack script starts at 1540, after a 4-byte number, always 4.
- The `LIST` block has its page count at 12, its entry size at 24, and its page table at 40. Page entries start at 24, as in 2.x.
- A background's header is 4 bytes longer than in 1.x: its next and previous backgrounds are at 24 and 28, and its parts start at 36. A card's header is the same as in 1.x.
- A part's name starts at 42, after a longer record that holds the part's colors. The low 4 bits of the kind byte give the kind. The high bits are set on many buttons.
- Every script, of a part, a card, or a background, follows the same 4-byte number.
- When bit `0x0400` of the 2-byte flags at 16 is set, a card or background has a 32-byte color table after its field text: 16 colors, 2 bytes each.
- A background button's highlight entry on a card is the byte `0x80`, not `1`.

Text is Mac Roman, like the Mac version's, with the same control characters for the system font's symbols.

## The resource fork

A stack's resource fork holds what HyperCard keeps outside the stack format: icons, cursors, sounds, fonts, and pictures, and the externals that scripts call. An external is compiled code in an `XCMD` resource, for a command, or an `XFCN` resource, for a function. Scripts call it by the resource's name, as they would call a handler, so a script that calls one looks as if it calls a handler that doesn't exist. scriptview lists the externals' names at the top of its output.

The Apple Event XCMDs stack, for example, carries `AESend` and 18 others, which let HyperCard 2.1 scripts send Apple events before HyperCard could run AppleScript.

## Scripts and indentation

Scripts are stored without indentation: HyperCard indents a script each time it shows it, and removes the indentation when it saves. Of the 2,609 scripts in Apple's 29 stacks, not one stored line starts with a space or a tab, although field text in the same stacks often does.

The indentation rules come from 12 stacks that their authors distributed with listings of their scripts, written out by tools such as Script Stripper, which save `the script` of each object as HyperCard hands it out. scriptview's indentation matches 7,444 of the 7,453 lines in those listings. The rules:

- Each level is two spaces.
- `on` and `function` start a handler at the left margin, and open a level. A new handler closes anything that an earlier one left open.
- `end` with the handler's name, as written, closes the handler and any block left open in it. In `on f-- x`, the name is `f--`, so `end f` doesn't close it. `end if` and `end repeat` close one block.
- `repeat` opens a level.
- `if … then` at the end of a line opens a level. `if … then` followed by a statement opens none.
- `then` can start the next line, after `if c`. It lines up with the `if`, and opens a level when nothing follows it.
- `else` lines up with its `if`. After `if … then x` on one line, a bare `else` on the next line belongs to that `if` and opens a level, which gives cascades:

  ```
  if a then x
  else
    if b then y
    else z
  end if
  ```

- `else` followed by a statement ends the `if`. `else repeat` ends the `if` and opens a loop.
- A line continued with `¬` stays at the level of the line it continues.
- Blank lines and comment lines take the current level.

HyperTalk strings have no escape characters, so `then` or `--` inside quotes never counts.
