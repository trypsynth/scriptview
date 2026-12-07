# Testing AppleScript

The format has no documentation, so the reference for every rule is the behavior of Apple's own tools: `osacompile`, which compiles, and `osadecompile`, which prints. scriptview is tested with probes, comparisons with `osadecompile` on large sets of real scripts, round trips through the compiler, and fuzzing. [Corpora](corpora.md) describes the sets of scripts.

## Probes

A probe is a small script that tests one thing. To learn how a construct is stored:

1. Write the probe, for example five lines that use the negated comparisons.
2. Compile it with `osacompile`.
3. Print it with `osadecompile`, and look at its tree with `scriptview tree`.
4. Compare scriptview's output with `osadecompile`'s.

Most of the rules in these notes started as a probe.

The probes are in `testdata/scripts`. On a Mac, `go run ./tools/genscripts` compiles them into `testdata/scpt` and saves `osadecompile`'s output in `testdata/expected`. `go test` compares scriptview's output with those files. `testdata/runonly` holds run-only copies of some probes, with scriptview's own output as the expected result. On a Mac, `go test` also compiles that output again and checks that the bytecode matches.

Note: Compiling a script that talks to an app makes macOS load that app's dictionary, which can launch the app. For System Events, macOS asks for permission first.

## Real scripts

Probes only find what you think to test. To find the rest, scriptview is compared with `osadecompile` on large sets of real scripts: the scripts that ship with macOS, and the scripts in public repositories on GitHub. See [Corpora](corpora.md#applescript).

### Comparing with osadecompile

`tools/corpus/compare.py` runs both tools on a list of files and saves a diff for each file that doesn't match. It ignores trailing whitespace, but not blank lines: a blank line too many is how scriptview once printed a CR LF in a comment. The approach is to fix the most common difference, run the comparison again, and repeat. The GitHub set is the most useful, because it has scripts from old compilers, scripts that use Objective-C, and every kind of odd formatting.

### Round trips

A run-only script has no syntax tree, so `osadecompile` can't print it, and there's nothing to compare with. The test for the bytecode decompiler is a round trip:

1. Decompile the bytecode.
2. Compile the result again with `osacompile`.
3. Compare the new bytecode with the original.

If the two are the same, the decompiled source means exactly what the original meant. `tools/corpus/roundtrip.py` runs this test on every script in a list, run-only or not.

A round trip only proves anything when the compiler is the same one that made the original. The GitHub set has two kinds of scripts:

- `.scpt` files from the repositories, compiled years ago by whatever AppleScript the author had. Today's compiler writes some of the same source differently, so some of these can never round-trip.
- `.applescript` sources, compiled on the test Mac. Every difference in these is a scriptview bug, or an app that isn't installed.

So the useful work list is the failures among the second kind. Grouping their diffs by the first instruction that differs shows which bug affects the most scripts.

A round trip also needs a full run after each change, not only a run of the failing scripts. A rule that fixes one script can break another: a new pair of parentheses can change the code of an expression that compiled correctly without them.

### Results

The latest results, on macOS 27.2, with `--macos 27`:

- macOS scripts: all 163 match `osadecompile`, and all 163 give the same bytecode in a round trip.
- GitHub: 11,927 of 12,222 give the same bytecode in a round trip. Of the 295 that don't, 194 don't compile on the test Mac, and 4 hold no script, only a `«data scpt…»` literal. Of the rest, the scripts compiled on the test Mac from their `.applescript` sources mostly name CotEditor, which a new install of macOS 27 lacks. Three more use a property's old synonym code, such as Calendar's `wr10` for `uid`, which no source compiles to any more, or a term of an app as a local variable inside a `tell` block, which needs its `local` declaration there. The `.scpt` files from the repositories that don't round-trip were mostly compiled by older versions of AppleScript, which compiled some of the same source differently, or with other versions of an app's dictionary.

Without `--macos`, about 60 fewer give the same bytecode. The rest of the difference is by design: scriptview keeps an old app name, such as `Address Book`, which the compiler on macOS 27 changes to `Contacts`, and names Font Book's terms, which macOS 27 can't compile.

### Versions of macOS

`osadecompile` prints some scripts differently on different versions of macOS. `tools/corpus/versions.py` runs `osadecompile` and `osacompile` on the GitHub set in [virtual machines](virtual-machines.md) of macOS 12 to 26, and saves the output of each version. `osacapture` does the same on the Mac it runs on. With the outputs saved, a comparison with any version needs no virtual machine: `tools/corpus/compare_versions.py` runs scriptview with `--macos` and each version, and compares its output with that version's.

The results, with `--macos` and each version, of 12,107 scripts:

| Version | Match |
| --- | --- |
| 12.5 | 12,096 |
| 13.7, 14.8, 15.7, 26.6 | 12,099 |
| 27.2 | 12,079 |

The differences between the versions come from the apps that they ship and from a few changes to dictionaries and date formats. See [Applications](../applescript/applications.md#versions). The printer itself is the same on all of them. On macOS 27, the test Mac had Xcode and other apps installed, which a new install lacks.

Most of the remaining differences have causes outside scriptview:

- Scripts for apps that aren't installed. `osadecompile` names their terms from the app's dictionary, and scriptview prints raw codes, or the other way around for an app that scriptview knows. In the round trip, some of these scripts don't compile without the app, or compile a raw code to something else. Some need access that macOS denies the compiler, or name a remote machine that it tries to reach.
- Scripts compiled by old versions of AppleScript, whose code the current compiler writes differently: an extra `GetResult` at the end of a script, or `time string of (current date)` as two references.
- `do shell script ("x" as string)`, where `osadecompile` drops parentheses that the script needs. With `--macos 27`, scriptview drops them too, as `osadecompile` on macOS 27 does. See [Output quirks](../applescript/quirks.md).

## Classic scripts

### AppleScript 1.1 and later

Current macOS opens the scripts of AppleScript 1.1 and later, so `osadecompile` gives a reference for them, as for any other script: run `compare.py` on the [classic scripts](corpora.md#classic-scripts) and the [localized scripts](corpora.md#localized-scripts), with scriptview's `--macos` set to the Mac's version. 17,785 of the 50,473 are run-only, or otherwise give no output from `osadecompile`, which the comparison skips. Of the other 32,688, on macOS 27:

- 28,973 match.
- About 3,100 differ only in text in Japanese, Chinese, Korean, Arabic, and other encodings, which `osadecompile` reads as Mac Roman, and scriptview reads in their encoding.
- About 600 have other differences. The largest groups are the names of applications that macOS finds through Launch Services, such as `Disk Copy.app`, which `osadecompile` prints as DiskImageMounter on a Mac where that's installed, and `Address Book`, which it prints as Contacts; typed constants from applications that aren't installed, which `osadecompile` names by another term with the same code in some scripts, such as `alias` for `«constant fsObalis»`, and leaves raw in others; and words that a hidden term of AppleScript's makes `osadecompile` put in bars, such as `|computer|`.

On a sample of 100 of these scripts, Mac OS X 10.6, in a [virtual machine](virtual-machines.md#mac-os-x-106), printed the same as macOS 27 for all but 2, one of them in the format of a date.

### AppleScript 1.0 and the beta

The scripts on [Apple's discs of 1993 and 1994](corpora.md#apples-discs-of-1993-and-1994) are the test of AppleScript 1.0 and its beta. Current macOS doesn't open any AppleScript 1.0 script, so there's no reference output. Mac OS X 10.6 opened 14 of a sample of 59 AppleScript 1.0 scripts from the larger set, and failed on the rest with "RefID doesn't match". These checks replace it:

- Every script decompiles with no placeholders left, and the output reads correctly by hand.
- The scripts that still have a syntax tree also decompile from their bytecode alone, as if they were run-only, and the two results agree. This check found the AppleScript 1.0 differences in handler parameters, list literals, and script objects that [File format](../applescript/file-format.md#applescript-10-files) lists.

The beta scripts have a better reference: the beta CD has plain-text copies of 16 of its 26 compiled scripts. scriptview's output matches them, apart from these differences:

- Beta spellings that scriptview prints in their 1.0 form: `on error … end error` as `try … on error … end try`, `actor` as `script`, `exit` as `exit repeat`, and `÷` as `/`.
- Names from the app's dictionary, which can differ from what the author typed: Quill's dictionary spells `Selection` and `Size` with capitals.
- Parentheses that the author wrote but the meaning doesn't need. The beta doesn't store parentheses at all.
- Terms from Excel 4, whose dictionary isn't on the discs, and print as raw codes.

The other 10 beta scripts belong to SimpleDialog, a sample app, and have no text copies. Their output reads correctly by hand.

Apple owns these scripts, so they aren't in the repository. The tests use synthetic files instead.

## Fuzzing

`go test -fuzz FuzzDecompile ./internal/scpt` feeds scriptview damaged files. Fuzzing found these bugs:

- Nodes that refer to themselves, which made the printer recurse until it crashed.
- A list of call arguments that loops back on itself, which made one function run forever.
- A binary property list with offsets past the end of the file.
- A marker character that the printer used internally, which could also appear in a string.
- Deep recursion in two helper functions.

Every walk over the object graph now has a limit. The inputs that found bugs are in `internal/scpt/testdata/fuzz`, and run with the normal tests.
