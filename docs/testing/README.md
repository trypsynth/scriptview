# Testing

scriptview reads formats that their makers never documented, so its tests check it against whatever else reads the same files: Apple's own tools where they still run, other readers, and the parts of a file that repeat each other. Most of the testing uses large sets of real files, which aren't in the repository; the tests in the repository use synthetic files and small samples.

| Format | Reference | Page |
| --- | --- | --- |
| AppleScript, from macOS 12 to 27 | `osadecompile` and `osacompile`, on each version | [Testing AppleScript](applescript.md) |
| Classic AppleScript, 1.1 and later | `osadecompile` | [Classic scripts](applescript.md#classic-scripts) |
| AppleScript 1.0 and its beta | the plain-text copies on Apple's discs, and round trips | [Classic scripts](applescript.md#applescript-10-and-the-beta) |
| HyperCard stacks and SuperCard projects | none: the files' own structure, and simpler readers | [Testing the classic formats](classic.md) |
| Automator workflows and shortcuts | Python's `plistlib`, and `compression_tool` | [Testing Automator and Shortcuts](automator-and-shortcuts.md) |

The other pages:

- [Corpora](corpora.md): the sets of real files, where they come from, the tools that collect them, and what's missing.
- [Virtual machines](virtual-machines.md): the older versions of macOS that give `osadecompile`'s output, and how to build them.

The kinds of test:

- **Unit tests and golden files**, in the repository: `go test ./...`. `testdata/scripts` holds small scripts that probe one feature each, compiled into `testdata/scpt`, with scriptview's expected output in `testdata/expected`.
- **Comparisons with a reference**, on a corpus: `tools/corpus/compare.py`, `compare_versions.py`, `check_workflows.py`, and `check_shortcuts.py`.
- **Checks of structure**, on a corpus: `tools/corpus/checkclassic`.
- **Sweeps**, which run scriptview on every file of a corpus, and list the files that fail or take too long: `tools/corpus/sweep.py`.
- **Comparing builds**: before a change is committed, the corpora are run with it and without it, and every difference is read.
- **Fuzzing**, with Go's fuzzer, on each reader.
