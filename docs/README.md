# scriptview notes

These pages describe the file formats that scriptview reads. Apple documented none of them. The descriptions come from reading the bytes of real files, compiling test scripts, and disassembling Apple's software. Where a statement is an inference rather than an observation, the page says so.

## AppleScript

These pages come from compiling test scripts with `osacompile`, reading the bytes, disassembling the AppleScript runtime of 1993, and comparing scriptview's output with `osadecompile` on more than 12,000 real scripts.

Format reference:

- [File format](applescript/file-format.md): containers, the header and trailer, the records, typed vectors, terms, strings, and the differences in AppleScript 1.0 and its beta.
- [Syntax tree](applescript/syntax-tree.md): how a script's source is stored, every node type, and the flags that record how you wrote it.
- [Bytecode](applescript/bytecode.md): handlers, every opcode, references, and how scriptview decompiles run-only scripts.
- [Corpus statistics](applescript/statistics.md): how often each structure occurs in real scripts.

Printing:

- [Terminology](applescript/terminology.md): where words such as `window` and `display dialog` come from, and when names need pipes.
- [Applications](applescript/applications.md): how a script remembers an app, and how `osadecompile` names it.
- [Output quirks](applescript/quirks.md): the rules of Script Editor's printer that scriptview copies.

About these notes:

- [Sources](applescript/sources.md): documentation, papers, mailing list posts, and tools.

## Automator

- [Workflow format](automator/format.md): where a workflow file is, its property list, the kinds of workflow, the actions that hold scripts, and how scriptview prints them.

## Shortcuts

- [Shortcut format](shortcuts/format.md): signed shortcuts, LZFSE, Apple Archives, the property list, actions, blocks, variables, and how scriptview prints them.

## HyperCard

- [Stack format](hypercard/format.md): the blocks of a stack file, where the scripts and field text are, card order, the differences in HyperCard 1.x, and how scriptview indents HyperTalk.

## SuperCard

- [Project format](supercard/format.md): the blocks of a project file, where the scripts, names, and field text are, card lists, groups, protected scripts, and standalone applications.

## All of them

- [Text encodings](text-encodings.md): the encodings of classic Mac OS, and how scriptview tells which one a file uses.
- [Disk images](disk-images.md): the HFS and HFS+ volumes of classic Mac disks, and the files that wrap them.

## Testing

- [Testing](testing/README.md): how each format is tested, and against what.
- [Corpora](testing/corpora.md): the sets of real files that scriptview is tested on, where they come from, and how to collect them again.
- [Testing AppleScript](testing/applescript.md): probes, comparisons with `osadecompile`, round trips, versions of macOS, classic scripts, and fuzzing.
- [Testing the classic formats](testing/classic.md): sweeps, the checks on stacks and projects, comparing builds, and fuzzing.
- [Testing Automator and Shortcuts](testing/automator-and-shortcuts.md): the checks against `plistlib`.
- [Virtual machines](testing/virtual-machines.md): older versions of macOS for `osadecompile`'s output, from macOS 12 back to Mac OS X 10.6.
