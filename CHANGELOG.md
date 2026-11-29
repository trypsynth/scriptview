# Changelog

## Unreleased

- scriptview takes folders: it finds every script and stack inside and prints each one after a line with its path. It also takes several files and folders at once.
- scriptview reads classic Mac disk images: HFS and HFS+ volumes, bare or with a partition map, as on CDs and hard disks, Disk Copy 4.2 and 6 images, `.dmg` images, and any of these in MacBinary files. It finds every script and stack on them, with their resource forks.
- `-o` writes each result to a file in a folder, in the same layout as the input.
- Added SuperCard projects and standalones, from SuperCard 1.0 to 4.5. scriptview prints every script in a project, labeled with its object and indented, including protected scripts, and `scriptview text` prints the text of its fields. Folders and disk images include projects, and `-o` writes a project's scripts to a `.supertalk` file.
- `-e` decodes a classic file's text in an encoding that you name, such as `-e korean`, when scriptview's guess is wrong. `scriptview encodings` lists the names.
- Fixed large run-only scripts, whose rebuilt syntax tree has more than about 32,000 parts. They printed garbled code, or ran for hours. Of about 50,000 classic scripts, 133 now print correctly, each in about a tenth of a second.
- Damaged stacks print what's left of them: scriptview reads on past a damaged block, and past a block with a flag in its size. 61 of about 39,000 stacks print more of their scripts and cards.
- Output matches `osadecompile` on 12,117 of 12,143 scripts from GitHub, up from 12,106. Fixed parentheses around Objective-C calls in conditions, `repeat with` lines, direct parameters and `its (…)` inside `repeat with` loops; handler names that start with `_`, such as `to _notify:x`; calls after two `¬` breaks, which print as `foo_(x)`; a comment after `end foo:`; `f to true`, which prints as `f with to`; raw `with` and `without` labels that have a name, such as `with number`; `given` labels that Standard Additions names, such as `path:`; and raw events with no parameters as parameter values.
- Fixed a second `¬` that printed as two after a one-line `tell … to` or `if … then`.
- Fixed old scripts that store a bare `version` as `version of current application`, untyped constants such as `«constant ****OGX:»`, and scripts whose whole value is one `«data scpt…»` blob, which printed nothing.
- `scriptview tree` shows wrapper records, such as precompiled references, instead of `?`.

## 0.4.0

- Added HyperCard stacks, from HyperCard 1.x, 2.x, and IIGS. scriptview prints every script in a stack, indented the way HyperCard's script editor shows it and labeled with its object, and `scriptview text` prints the text of the stack's fields.
- HyperCard indentation matches 12 listings of scripts written out by HyperCard: continued lines stay at their statement's level, and `else` cascades, `then` on its own line, and `else repeat` indent as HyperCard does.
- Stacks in Japanese, Chinese, Korean, and Cyrillic decode in their own encodings, told apart by their fonts and text, and password-protected stacks, whose header is scrambled, print their scripts.
- The command, check mark, diamond, and Apple symbols of the Chicago font, which stacks store as control characters, print as ⌘, ✓, ◆, and the Apple logo.
- Scripts in AppleScript inside stacks, from HyperCard 2.2 on, are decompiled with HyperCard's terms, which classic scripts now also get.
- Japanese text decodes with Apple's own Mac Japanese table, which adds circled numbers, Roman numerals, and vertical forms, and no longer decodes byte pairs that Mac Japanese lacks.
- English text with curly quotes, such as "haven’t", and French and German text are no longer mistaken for Japanese. Of about 50,000 classic scripts, 2,091 print their quotes, dashes, and bullets correctly where they printed half-width katakana.
- Classic scripts in Chinese, Korean, Turkish, Russian and other Cyrillic languages, Arabic, and Hebrew decode in their own encodings, which scriptview tells from their text. About 1,800 of 50,000 classic scripts now print in their language instead of in garbled Mac Roman.
- Styled field text decodes run by run in each run's font, so Japanese in Osaka reads as Japanese in an English stack, and "Frédéric" in a Roman font reads correctly in a Japanese one.
- Symbols in Japanese text, such as ©, ™, ®, curly quotes, and ellipses, print as themselves instead of as half-width katakana, as in "©1993" for "ｩ1993".
- Japanese text with a few strings in a Roman font is still read as Japanese, and the Roman strings read as Mac Roman.
- An application specifier that holds an empty alias before the one with the name now prints the name, not a placeholder.
- For a stack with its resource fork, scriptview lists the stack's external commands and functions before its scripts.

## 0.3.1

- Removed the `strings`, `idents`, `ints`, `handlers`, and `dump` commands, which date from before scriptview could decompile. `decompile`, `bytecode`, `disasm`, and `tree` remain.
- Run-only output compiles back to the same bytecode for 11,887 of 12,150 scripts from GitHub, up from 11,632.
- Rebuilt `local` declarations, which run-only scripts don't store, from the order of each handler's variables.
- Run-only output keeps `use` statements and `property parent` inside script objects, and refers by name to a script object or handler that another property holds, instead of writing it twice.
- Objective-C calls in run-only scripts with no `use` statement print as `foo_bar_(x, y)`, since `foo:x bar:y` needs one.
- Fixed more run-only parentheses: an explicit `get` or a labeled call passed as a parameter, a labeled call used as an index or operand, `(a reference to x)` as a container, and `do shell script ("x" & password)`.
- Run-only output keeps `property parent`, an explicit `on run` handler that is empty or ends in a blank line, `on run argv as text`, `application (get "X")`, applications given by URL, and `my POSIX file x` inside a `tell` block.
- Fixed run-only output of `set {a} to x` and `set {text:t} to x`, and of `[a, b] of x`.
- Fixed parentheses around an Objective-C call or a command used as a container, as in `item 2 of (x's foo:y)` and `(make x)'s f()`, and around `(x ^ 2) ^ 0.5`.

## 0.3.0

- Old Japanese scripts decode as Shift JIS instead of printing garbled text.
- Scripts from classic Mac OS get the terms of about 80 classic scripting additions and apps, such as the Finder, HyperCard, and the Scriptable Text Editor, which cuts their raw codes from 257 to 23.
- AppleScript 1.0 scripts use Apple's own symbol table, read from the AppleScript 1.0 extension, which fixes 5 symbols that were guessed wrong, including `true` and `false`.
- Added scripts from the AppleScript 1.0 beta (`FasdUAS 0.95`), which use other node letters, layouts, and symbols. The 16 beta scripts that came with plain-text copies decompile to the same code, apart from wording such as `actor` for `script`.
- Run-only AppleScript 1.0 scripts decompile, including handler parameters, list literals, and script objects.
- Run-only output compiles back to the same bytecode for 11,632 of 12,150 scripts from GitHub. Fixed `get` on `repeat with` loops, handler arguments, and `whose` containers, `copy`, properties in their original order, labeled handler parameters, nested destructuring such as `set {{a, b}, c} to x`, `its «class x»`, `«property x» of application "A"`, `id` values, and the ends of element ranges.
- Fixed `-- copy (incomplete)` lines in run-only scripts from early compilers, which keep a `copy` statement's value as the script's result.
- Output matches `osadecompile` on 12,105 of 12,143 scripts from GitHub and on all 163 scripts that ship with macOS 26.
- Fixed parentheses around `not (exists …)`, `a reference to (… whose …)`, comparisons inside comparisons, `my x` in arithmetic, a minus sign before a reference or a call, and a reference after `id`.
- Fixed escaping inside `|pipes|`, and `app` used as a name.
- `front` and `back` print as written instead of as `beginning` and `end`.
- Reals print with at most 12 decimal places, like Script Editor. Run-only output keeps every digit.
- Long text stored in one block decodes correctly.
- `AppleScript Editor` gets Script Editor's terms.
- Classic scripts print `window` and `application`, not `Window` and `Application`, which one old scripting addition used.
- Terms that only old Mac OS versions define, in the QuickDraw, table, and accessory suites, no longer replace newer names.
- The docs are now a reference for the format: every record, typed vector kind, syntax tree node, and opcode, with how often each occurs in real scripts.

## 0.2.0

- Added classic Mac OS scripts: scriptview finds the script in a resource fork, in `._name` files and `__MACOSX` folders, and in MacBinary and BinHex files.
- Added AppleScript 1.0 scripts (`FasdUAS 1.00`), with their old headers, symbol table, class codes, and empty lists.
- `scriptview file.scpt` decompiles without a command, and `-h` and `--help` print the help.
- macOS release binaries are signed and notarized.
- Release binaries are tested before they're published.

## 0.1.0

- Initial release.
