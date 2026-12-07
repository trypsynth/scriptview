# Testing the classic formats

No tool that runs on a current Mac prints a HyperCard stack or a SuperCard project, so the stacks and projects have no reference output to compare with. Instead, scriptview is tested on the [corpora](corpora.md) in other ways:

- Every file must read without a crash or an error.
- The parts of a file that repeat each other must agree, such as a stack's header and its card list.
- Where a separate method can find the same thing, the two must agree.
- Each change is checked against the previous build's output on every file.

There are also tests with synthetic files, and fuzzing. Classic compiled scripts are the exception: `osadecompile` reads most of them. See [Testing AppleScript](applescript.md#classic-scripts).

The numbers on this page are from the corpora as collected in December 2026, unless they say otherwise. Some checks were last run on the first corpora, which had 38,879 stacks, 876 projects, and 51,161 classic scripts, among them the sets that are still [missing](corpora.md#missing).

## Every file reads

`tools/corpus/sweep.py` runs scriptview on every file in a folder, 8 at a time, and lists the files that fail, take more than 15 seconds, or take more than a second:

```
go build -o /tmp/sv ./cmd/scriptview
SCRIPTVIEW=/tmp/sv python3 tools/corpus/sweep.py ~/scriptview-corpus/classic/stacks/files
SCRIPTVIEW=/tmp/sv python3 tools/corpus/sweep.py ~/scriptview-corpus/classic/stacks/files text
```

With the current build:

- The 34,565 stacks from discmaster print their scripts in 62 seconds, and their field text in 78. One fails: a 514-byte piece of a stack.
- The 5,023 stacks from HyperCard Online print their scripts in 8 seconds, and their field text in 9.
- The 2,429 SuperCard files print their scripts in 13 seconds, and their field text in 13. scriptview turns away the folder's other 587 files, which aren't projects.
- The 48,624 classic scripts print in 3 minutes 43 seconds, and the 4,141 localized scripts in 16 seconds.
- The 1,498 Japanese, European, and IIGS stacks all read.

The sweep over the classic scripts once found 4 run-only scripts, of 570 to 700 KB, that took 20 seconds or ran for hours. The syntax tree that scriptview rebuilds from a run-only script's bytecode had 16-bit node IDs, like the trees in files, and these scripts need more than 32,767. Their IDs wrapped around, and the tree tangled. With 32-bit IDs, each prints in a tenth of a second.

## Stacks

`tools/corpus/checkclassic` checks what a stack repeats:

```
go run ./tools/corpus/checkclassic -v stacks ~/scriptview-corpus/classic/stacks*/files
```

Of the 38,140 stacks:

| Format | Stacks | Without private access | Card count matches the header |
| --- | --- | --- | --- |
| HyperCard 2.x | 28,185 | 28,164 | 28,103 |
| HyperCard 1.x | 9,329 | 9,326 | 9,290 |
| HyperCard IIGS | 549 | 547 | 546 |
| Other programs | 77 | 77 | 73 |

In all 101 stacks whose card counts don't match, scriptview finds fewer cards than the header says, and in 21 of these, none. A Python script that walks each file's blocks, separately from scriptview, finds that 18 are truncated, and 74 have damaged blocks. The other 9 are whole, and have fewer cards than their headers say, or card lists with entries of 0 in place of cards, as in a stack whose list has 5 such entries and is 5 cards short.

The same check found a bug: scriptview read the card list of HyperCard 1.x stacks at the wrong offset. It found none of their cards in it, and took the cards in the order of the file, which hid the bug, except in 9 stacks, where the wrong reading found one card by chance, and scriptview printed only that one, of up to 6,462.

Other checks on stacks:

- 24 stacks have private access, which scrambles part of the header. 23 of them have scripts, and scriptview prints them.
- Stacks hold 1,432 scripts in AppleScript. All of them decompile, with no placeholders left.
- 12 stacks came with listings of their scripts that tools such as Script Stripper wrote out, with HyperCard's indentation. scriptview's indentation matches 7,444 of the 7,453 lines. One more stack came with a listing, but its listing isn't indented, so it isn't used.
- The source code of stackimport, an open-source converter of HyperCard 2.x stacks, agrees with scriptview on every structure that both read.

## Projects

`checkclassic projects` counts the projects in a folder, by format, and the scripts that scriptview finds in them:

```
go run ./tools/corpus/checkclassic projects ~/scriptview-corpus/classic/supercard/files
go run ./tools/corpus/checkclassic notprojects FOLDER...
```

Every one of the 1,283 projects reads. They hold about 238,000 scripts, and 9,958 of them are tokenized scripts that scriptview rebuilds. `notprojects` checks that scriptview's header check takes no other file for a project: it takes none of the 37,222 stacks, the 48,624 classic scripts, or the 40,673 files from GitHub, and turns away the 41 Mac3D files.

A SuperCard project is full of old memory, so the main test is whether scriptview finds every script without picking up the old pieces of scripts. The reference was a separate, simpler tool: a Python script that walked the block table, and took every record in a block that looked like a script, without following the rules for windows, cards, and objects. It isn't in the repository. On the first corpus, it found 49,294 distinct scripts that are ASCII and have a handler:

- scriptview prints all but 97 of them. 48 of the 97 are menu scripts that SuperCard copied into the project's block, which may be left over from older menus.
- scriptview prints 412 such scripts that the simpler tool misses.
- scriptview names the object of 97.6% of the objects' scripts. It prints the rest under the card or background, without naming the object.

Other checks on the first corpus:

- Of the 41,408 protected scripts, 41,401 decode.
- Of 195,725 records of field text, 2,606 are empty, and in all the rest, the style runs fit inside the text. Every card's record of its background's field text reads.

## Disk images

There are synthetic tests for each container: HFS and HFS+ volumes, built by `internal/hfs/hfstest`, inside a partition map, a GUID partition table, and Disk Copy 4.2, Disk Copy 6, and `.dmg` images. One test checks the back-references of ADC, the compression that Disk Copy 6 uses.

[Disk images](../disk-images.md) lists the real disks that scriptview was tested on: a System 7.1 hard disk, a Mac OS 9.1 hard disk, a Japanese Mac OS 8.6 install CD, and others. `hfsextract`, which the collectors use, reads every disk image of HyperCard Online with the same code. No real compressed `.dmg` has been tested yet.

## Text encodings

[Text encodings](../text-encodings.md#detection) gives how many stacks and scripts read in each encoding. The rules were checked on samples of each result: the stacks and scripts that read in an encoding other than Mac Roman, the ones that a change of rules turned away, and the scripts from localized discs, whose paths give their language.

## Comparing builds

Before a change is committed, scriptview runs on the corpora with the change and without it, and every difference in the output is read. A change should change only what it means to. Some examples:

- Reading folders: 1,000 files, across three commands, print the same as in 0.4.0, with the same exit codes.
- Reading disk images: 700 files print the same as in 0.4.0.
- Adding SuperCard: 3,000 stacks and scripts print the same as before.
- Adding SuperCard's field text: the scripts of 5 projects changed, all in object IDs above 65,535, which scriptview had cut to 16 bits. Field text had first counted toward the guess at the encoding, and it changed the encoding of 5 more projects for the worse. So the guess uses only scripts and names.
- Bounding the resource fork reader: every stack and project prints the same as before.
- Checking disk signatures more closely: 9 classic scripts that have `H+` or `BD` at offset 1024 by chance, which scriptview had taken for disk images since it started reading disk images, print the same as in 0.4.0 again.
- Widening the IDs of rebuilt syntax trees: 133 run-only classic scripts changed, all of them large enough to have run out of 16-bit IDs. Their old output had 282 damage markers, and the new output has none. No GitHub script changed, in either `decompile` or `bytecode`.
- Reading past damaged blocks: 61 stacks changed, all of them damaged. Their output has every script line it had before, and more, and their field text only gained text and better labels.
- Reading HyperCard 1.x card lists at the right offset: 1,312 stacks changed only in the order of their cards.
- Reading Western symbols, such as `©` and `≠`, in text that reads as Japanese: scripts and stacks gained `©`, `≠`, `∆`, and curly quotes in place of half-width katakana. A first version of the rule took Japanese with kanji inside a Latin word, such as `--n　日付fld`, for Mac Roman. A script that pairs each removed line with its replacement found the cases, and the final rule loses no Japanese in any stack.
- Fixing the classic scripts' differences from `osadecompile`: of the 415 scripts that changed, 333 came closer to `osadecompile`'s output, 202 of them to an exact match, and none moved further from it.

## Fuzzing

The Go fuzzer feeds each reader damaged files, built from the synthetic test files. A reader may fail on them, but must not crash or hang:

- `FuzzParse` in `internal/hypercard`, for stacks. It found a crash on a damaged first block.
- `FuzzParse` in `internal/supercard`, for projects. It sets the length in the header to the file's length, so that damaged projects get past the header.
- `FuzzOpen` and `FuzzNDIF` in `internal/hfs`, for volumes and Disk Copy 6 images.
- `FuzzUnwrap` in `internal/classic`, for MacBinary, BinHex, AppleSingle, AppleDouble, and resource forks. It found a resource fork whose types all claimed the same resources, which made the reader list each resource thousands of times. A damaged fork could have made that billions.

To run one, for example for a few minutes:

```
go test ./internal/hfs -run '^$' -fuzz FuzzOpen -fuzztime 5m -fuzzminimizetime 3s
```

Without `-fuzzminimizetime`, the fuzzer can spend minutes making each new input smaller, and look stuck.

## Known gaps

- Real compressed `.dmg` images haven't been tested.
- 28 projects in the first corpus were saved by several versions of SuperCard. Comparing each version's output would check the rules for each format, but it hasn't been done.
