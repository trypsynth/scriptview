# Changelog

## Unreleased

### Added

- Shortcuts from Apple's Shortcuts app (`.shortcut`): signed, binary, or XML. scriptview lists the actions, indented in blocks, with their settings and variables, and prints the scripts of Run AppleScript, Run JavaScript for Mac Automation, Run Shell Script, and Run Script Over SSH actions.
- Automator workflows print each action's settings under it, such as the folder that Copy Finder Items copies to, and the workflow's variables. An action's line says when it's disabled, ignores its input, or shows when the workflow runs.
- The tokenized scripts of SuperCard 2 standalones, which have no source text. scriptview rebuilds each one from its tokens, without its comments, where it used to print a comment in its place.
- HyperCard 2.4's PowerPC standalones, whose data fork has the application's code before the stack.

### Changed

- A CR LF inside a string prints as `\r` and a line break, which compiles back to the same string. With `--macos`, it prints as two line breaks, as `osadecompile` prints it.

### Fixed

- The objects of recorded commands, which a recorded script stores as precompiled references, such as `select file "Read Me" of folder "Docs" of startup disk`, `empty trash`, and lists of them. Before, they printed as `<lit13>`.
- A `return` without a value in a script from AppleScript 1.1. Before, it printed as `return <ref-24>`.
- `word in front of x`, `word in back of x`, and `word behind x`. Before, they printed as `word front of x` and `word back of x`.
- `every` with a class that has no plural form, such as `every selection-object`, and with a property, such as the Finder's `every container window`. Before, they printed as `selection-objects` and `container windows`, which don't compile.
- `x of y` in scripts from some old compilers, which mark it with flags that otherwise mean `x in y`.
- Spanish text in classic scripts and stacks, which read as Central European when it had `¿` or `¡`: `¿Desea…` printed as `ņDesea…`.
- With `--macos`, an application that macOS doesn't have by its recorded name, such as a localized Script Editor, `Editor de scripts`, or SimpleText, is found by the creator code in its alias, as `osadecompile` finds it: `Script Editor` and `TextEdit`.
- With `--macos`, the name of an application that macOS can't find has its accented letters decomposed, as `osadecompile` prints the names of files.
- The cards of HyperCard 1.x stacks print in the stack's order. scriptview read the card list at the wrong offset, found no cards in it, and printed them in the order of the file, and in 9 stacks whose wrong reading happened to find a card, printed only that one.
- Western text, such as `©` or a curly quote, in a script that reads as Japanese: `-- © 2000` printed as `-- ｩ 2000`.
- A rule of bullets and no-break spaces, `• • •`, in a classic script, which made the script read as Hebrew, so that it printed as `% % %`.
- `property x : ¬`, with a line break after the colon, which printed as `property x :¬`.
- An identifier with an accented letter in a classic script, which AppleScript stored without the accent, such as `élem`. It prints as `osadecompile` prints it, `|elem|`, and an old identifier that is now a term, such as `Password`, prints as `|password|`.
- `characters from x to y` in scripts from old compilers, which printed as `characters x thru y`.
- AppleScript 1.x's `returning`, as in `make new document returning theDoc`, which printed as `set theDoc to make new document`.
- A script whose syntax tree is damaged, with no node types, prints from its bytecode. Before, it printed as `<1>`.
- An application named in a specifier whose bytes held "alis" in a word before the alias, such as "localisation". Before, its name printed as garbage.
- With `--macos`, a code that only a constant names, such as the Finder's `«class ctrl»`, which classic Finders called `control panels folder`, prints raw, as `osadecompile` prints it. 2,355 more classic scripts print exactly as `osadecompile` prints them.
- With `--macos`, an application whose classic name has a slash, such as `MW C/C++ 68K`, prints as `osadecompile` prints it: the first time as the part after the slash, `C++ 68K`, and in full after that.
- A command's parameter that no dictionary names for that command, such as `open x given «class usin»:y`, which printed with another command's label: `open x until y`, or `display dialog … without with icon`. With `--macos` it prints raw, as `osadecompile` prints it, `open window "x" given «class prdt»:{…}` too; without it, a label is named only when the command has a parameter by that name, as classic `choose file name`'s `with prompt`, or when it's one of the core suite's, such as `with properties`.
- With `--macos`, a code that only a constant names, such as `path to`'s folders, prints raw where a class or a property goes, as `«class desk» of x` and `(«class temp» as string)`. Without `--macos`, these take Standard Additions' current names: `temporary items folder`, not `temporary items`.
- With `--macos 27`, `do shell script x as string` prints without parentheses, as `osadecompile` on macOS 27 prints it. A run-only script keeps them, since it has no `osadecompile` output to match, and the script needs them.
- Ranges in scripts from old compilers with flags 0x600, such as `characters 1 thru (n - 1)`, which printed as `characters from 1 to (n - 1)`, and with the alternate syntax bit, which printed as `through`.
- `x of y` in scripts from old compilers that also set the possessive bit, which printed as `y's x`.
- `every «class crow» from a to b`, a range of a class with no name, which lost its `every`.

Run-only scripts print correctly in more cases:

- `return` of a Standard Additions command, such as `return offset of a in b`, in a script with `use` statements. Before, the value was lost and the script printed a bare `return`.
- `property parent : class "NSObject"`, which AppleScriptObjC apps use. Before, it was left out.
- `my (display dialog "a")` and other commands sent to `me` with a direct parameter, and `my (current date)` outside a `tell` block. Before, the first lost its `my`, and the second printed `current date me`, which doesn't compile.
- A global named like a term, such as `global selection` in a handler, and a local such as `local password`.
- `{a of b, c} of x`, where an item is itself a reference, and `{name, file} of item 1 of x`.
- A property that a handler also declares global. Before, it printed as a top-level `global`, with its value lost.
- `a reference to my NSWorkspace's sharedWorkspace`. Before, it lost its `my`, and the name, which isn't a variable, didn't compile.
- `set its location to x` in a handler with a variable named `location`. Before, it lost its `its`, which set the variable.
- `name of (get item 1)` inside a `tell` block, and `{} of desktop`.

## 0.6.0

### Added

- scriptview reads Automator workflows (`.workflow`) and applications that Automator made (`.app`). It lists the actions of the workflow in order. Under each Run AppleScript, Run JavaScript, and Run Shell Script action, it prints the script. For a shell script, it also gives the shell and how the script takes its input. Folders and disk images include workflows, and `-o` writes the listing of a workflow to a `.txt` file.
- Action names print in the language of the Mac that saved the workflow.
- Every app prints by its name, for example `application "Firefox"`, with the terms of its dictionary if scriptview has it. Before, an app that the Mac didn't have, or any app that doesn't ship with macOS on other systems, printed as `application "Firefox.app"`. The output is now the same on every system.
- On a Mac, scriptview reads the dictionaries of the installed apps whose dictionaries it doesn't carry. Before, it printed their terms as raw codes, such as `«class pURL»`.
- scriptview carries the dictionaries of macOS 12 to 27. It names terms that newer versions dropped, such as Font Book's `font collection`. Where the versions name a term differently, it prints the newest name.
- The `--macos` option prints AppleScript exactly as `osadecompile` does on a new install of one version of macOS: 12, 13, 14, 15, 26, or 27, for testing. The versions name some apps differently. For example, macOS 12 prints `application "System Preferences"`, and macOS 13 to 26 print `application "System Settings"`.
- New tools in `tools/corpus` collect AppleScript files from GitHub, and save the output of `osadecompile` and `osacompile` on several versions of macOS in virtual machines.
- The README has a section for each format, and the docs describe the Automator workflow format.

### Fixed

- Inside a `tell` block of an app with an `.sdef` dictionary, such as Calendar or Finder, `type`, `specifier`, `location specifier`, `any`, and `rectangle` print as the app names them, not as `type class`, `reference`, and so on. A variable with one of these names gets pipes there, and doesn't inside TextEdit, Preview, or Script Editor.
- A `use application` statement inside a script object imports the app's terms only inside that script object. Before, it applied to the whole script.
- A CR LF line ending inside a comment or a string prints as two line breaks, as Script Editor shows it. Before, it printed as one, which removed a blank line.

Run-only scripts print correctly in more cases:

- `whose` clauses inside `a reference to`, and lists of `it`.
- Script objects: a property that holds a copy of a script object, a script object defined in `on run`, globals used only inside script objects, and globals and locals in nested script objects.
- `local` declarations in an explicit `on run` handler and in handlers with `given` parameters that take `true` or `false`.
- `use` statements: after other declarations, between handlers, in the middle of a script, with code before a nested `use`, and with `delay` and `path to`.
- `using terms from` inside `on run` and inside `tell` blocks, and `application id "…"` inside a handler.
- `true` and `false` parameters print in their original order, in lists, and in patterns given to a handler.
- `get` in comparisons, in `not (get x)`, in `set` of a property, and before `as`. `{key:x} of y`, one-item `{x} of y`, and one-item nested patterns.
- `my (current date)`, a bare `it`, `its result`, and `my (call)` inside `tell` blocks. `its hours` and `its minutes`.
- Range ends written as item references, `ASCII character` with an operator in its argument, labeled calls used as operands, `«class from»`, `error to (number)`, copies of records into patterns, and values that follow `to`.
- `my (…)` works for every Standard Additions command that takes no direct parameter. Before, it worked for a fixed list of 16 commands.

## 0.5.0

### Added

- You can give scriptview a folder. It finds every script and stack in the folder, at any depth, and prints each one after a line with its path.
- You can give scriptview more than one file or folder at a time.
- scriptview reads classic Mac disk images. It reads HFS and HFS+ volumes, with or without a partition map, as on CDs and hard disks. It also reads Disk Copy 4.2 and 6 images, `.dmg` images, and all of these inside MacBinary files. It finds every script and stack on the image, with its resource fork.
- The `-o` option writes each result to a file in a folder. The folder has the same layout as the input.
- scriptview reads SuperCard projects and standalones, from SuperCard 1.0 to 4.5. It prints every script in a project, including protected scripts. A comment names the object of each script, and the script is indented. `scriptview text` prints the text of the project's fields. Folders and disk images include projects, and `-o` writes the scripts of a project to a `.supertalk` file.
- The `-e` option sets the text encoding of a classic file, for example `-e korean`. Use it when scriptview selects the wrong encoding. `scriptview encodings` lists the names that you can use.
- `scriptview tree` shows wrapper records, such as precompiled references. Before, it showed `?` for them.

### Fixed

- Output is the same as `osadecompile` output for 12,117 of 12,143 scripts from GitHub. Before, 12,106 were the same.
- scriptview adds parentheses around an Objective-C call inside a `repeat with` loop in more places: in conditions, on the `repeat with` line, in direct parameters, and in `its (…)`.
- A handler name that starts with `_` prints in the `foo:x` form, for example `to _notify:x`.
- A call that comes after two `¬` breaks prints in the `foo_(x)` form.
- No space comes before a comment after `end foo:`.
- A handler call with a `true` or `false` value prints with `with` or `without`. For example, `f to true` prints as `f with to`.
- A raw `with`, `without`, or `given` label prints with its name when one exists, for example `with number` and `given path:x`.
- A raw `«event …»` with no parameters of its own has no parentheses when it is the value of a parameter.
- Two `¬` breaks after a one-line `tell … to` or `if … then` print as two. Before, they printed as three.
- A bare `version` in an old script prints as `version`. Old compilers stored it as `version of current application`.
- An untyped constant that has no name prints as `«constant ****…»`.
- A script that holds only one `«data scpt…»` value prints that value. Before, it printed nothing.
- Large run-only scripts print correctly. These are scripts whose rebuilt syntax tree has more than about 32,000 parts. Before, they printed garbled code or ran for hours. Of about 50,000 classic scripts, 133 now print correctly, each in about 0.1 seconds.
- scriptview prints what is left of a damaged stack. It reads past a damaged block, and past a block that has a flag in its size. Of about 39,000 stacks, 61 now print more of their scripts and cards.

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
