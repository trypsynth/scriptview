# scriptview

**The Swiss army knife for Mac script formats, from HyperCard to Shortcuts.**

scriptview prints the code inside Mac script files, from 1987 to today. It runs on macOS, Linux, and Windows, and needs no Mac, no emulator, and none of the apps that made the files.

| Give it | It prints |
| --- | --- |
| Compiled AppleScript (`.scpt`, `.scptd`, applets), from 1993 to macOS 27 | The source, line for line as `osadecompile` prints it. Run-only scripts, which have no source, are decompiled from their bytecode. |
| JavaScript for Automation | The source |
| Automator workflows | Each action, with its settings and scripts |
| Shortcuts | Each action, with its settings, variables, and scripts |
| HyperCard stacks | Every script, indented as HyperCard indents them |
| SuperCard projects and standalones | Every script, even ones stored without their source |
| Folders and classic Mac disk images | Everything above that's inside them |

A run-only script is one that `osadecompile` can't open:

```
$ osadecompile Backup.scpt
osadecompile: Backup.scpt: errOSASourceNotAvailable (-1756).

$ scriptview Backup.scpt
-- Decompiled from run-only bytecode: comments and original formatting are not recoverable.

property backupFolder : "Backups"
tell application "Finder"
	set docs to every file of (path to documents folder) whose name extension = "pages"
	repeat with d in docs
		duplicate d to folder backupFolder of (path to desktop folder) with replacing
	end repeat
end tell
display notification ((count docs) as text) & " files backed up"
```

It's for:

- **Security work.** Mac malware often hides in run-only AppleScript. scriptview reads it on any system, so it fits in a Linux pipeline.
- **Old disks and archives.** Point it at a disk image from 1995, and it prints every script, stack, and project on it, in any of the classic Mac text encodings.
- **Old scripts of your own** that current macOS refuses to open ("data format obsolete"), or that are left on a Mac you no longer have.

It's tested against real files, not only examples:

- AppleScript: 12,107 scripts from GitHub match `osadecompile` on macOS 12 to 27, apart from 8 to 28 on each version, and 28,973 scripts from classic Mac OS match it on macOS 27. Run-only decompiling is tested by compiling the output again: 11,927 of 12,222 give back the same bytecode, and most of the rest name apps that the test Mac doesn't have.
- HyperCard: 38,879 stacks, with no failures.
- SuperCard: all 1,283 projects and standalones that could be found.
- Automator and Shortcuts: 3,647 workflows and 2,049 shortcuts, all matching.

## Install

Download a binary for macOS, Linux, or Windows from the [releases page](https://github.com/trypsynth/scriptview/releases).

Or build it yourself with Go 1.26 or later:

```sh
go install github.com/trypsynth/scriptview/cmd/scriptview@latest
```

## Use

```sh
scriptview MyScript.scpt
```

This prints the script's source. It's the same as `scriptview decompile MyScript.scpt`. The same works for a workflow, a stack, or a project.

Other commands:

- `decompile`: the source code.
- `bytecode`: an AppleScript's source code, rebuilt from the bytecode only.
- `disasm`: an AppleScript's bytecode as annotated assembly.
- `tree`: an AppleScript's raw syntax tree, for debugging.
- `text`: the text of a HyperCard stack's or a SuperCard project's fields.
- `encodings`: the text encodings that `--encoding` takes.

### Folders and disk images

Give scriptview a folder, and it finds every script, workflow, stack, and project inside, at any depth, whatever the files are named. It prints each one after a line with its path, such as `==> Old Disk/Scripts/Backup <==`. Other files are passed over. You can give it several files and folders at once.

A classic Mac disk image works the same way: scriptview reads HFS and HFS+ volumes, the formats of Mac floppies, hard disks, and CDs, so you can read the scripts, stacks, and projects on an old disk without a Mac or an emulator. It takes bare images (`.dsk`, `.hda`, and `.toast` files), CDs and hard disks with a partition map, including Mac and PC hybrid `.iso` files, Disk Copy 4.2 and 6 images (`.img` and `.smi`), `.dmg` images with HFS+ volumes, and any of these in a MacBinary file. A Disk Copy 6 image needs its resource fork, as on a Mac or in a MacBinary file. It finds files' resource forks on the image, and opens images that it finds inside an image or a folder.

To keep the results, add `-o` and a folder. scriptview writes one file for each script, workflow, stack, or project, in the same layout as the input: `Old Disk/Scripts/Backup.scpt` becomes `Backup.applescript`, a workflow's actions and scripts go in a `.txt` file, a stack's scripts in a `.hypertalk` file, and a project's in a `.supertalk` file. Characters that Windows doesn't allow in file names, such as `:`, become `_`.

```sh
scriptview -o decompiled "Old Disk"
```

### Text encodings

scriptview works out which encoding a classic Mac OS file's text uses, such as Mac Roman or Mac Japanese. When it guesses wrong, name the encoding with `-e`:

```sh
scriptview -e korean MyScript.scpt
```

`scriptview encodings` lists the names. With `-e`, all of the file's text decodes in that encoding, including a stack's text in other fonts. See [Text encodings](docs/text-encodings.md).

## AppleScript

Give scriptview a compiled script (`.scpt`), a script bundle (`.scptd`), or an applet (`.app`), and it prints the source. On a Mac you can do this with `osadecompile`, and scriptview prints the same code, laid out the same way, line for line.

Where `osadecompile` can't find an app that a script uses, scriptview prints better source. `osadecompile` then prints the app's file name and raw codes, such as `application "Xcode.app"` and `every «class proj»`. scriptview prints every app by its name, with the terms of every dictionary that it has, the same on any system: `application "Xcode"` and `every project`. It carries the dictionaries of the apps that ship with macOS 12 to 27, from every one of those versions, and of Xcode. On a Mac, it also reads the dictionaries of the apps installed there. A renamed app keeps the name that the script uses, such as `System Preferences`, with its new app's terms.

For testing, `--macos` and a version (12, 13, 14, 15, 26, or 27) make scriptview print exactly what `osadecompile` prints on a new install of that version. The versions differ in which apps they ship: for the same script, `osadecompile` on macOS 12 prints `application "System Preferences"`, macOS 13 to 26 print `application "System Settings"`, and macOS 27 prints `application "System Preferences.app"`, because it no longer finds the app.

It also reads JavaScript for Automation (JXA) scripts and `.scpt` files that hold plain text.

### Classic Mac OS scripts

scriptview reads classic Mac OS scripts too, back to AppleScript 1.0 in 1993, including ones in Japanese, Chinese, Korean, Turkish, Russian, Arabic, and Hebrew. Current macOS refuses to open many of these ("data format obsolete"). Before Mac OS X, a compiled script kept its data in the file's resource fork. scriptview finds it in the resource fork itself (on a Mac), in the `._name` file or `__MACOSX` folder that a Mac makes when it copies or zips the file, and in MacBinary (`.bin`) and BinHex (`.hqx`) files.

### How well it works

scriptview is tested against `osadecompile` on two sets of scripts:

- The 163 compiled scripts that ship with macOS 26: all 163 match.
- 12,107 compiled scripts from 4,557 public AppleScript repositories on GitHub, decompiled by `osadecompile` on new installs of macOS 12, 13, 14, 15, and 26, in virtual machines, and on a Mac with macOS 27. With `--macos` and the same version, scriptview matches 12,096 of them on macOS 12, 12,099 on macOS 13 to 26, and 12,079 on macOS 27.

Most of the scripts that don't match name apps that one Mac has and another doesn't: `osadecompile` prints an app it can't find by its file name and raw codes. The rest are a few scripts that `osadecompile` prints in a way that depends on the Mac. For details, see [Testing](docs/testing/applescript.md).

### Run-only scripts

A run-only script has no source code in it, only bytecode. scriptview decompiles the bytecode, so you can still read these scripts. Some things are lost when the script is compiled, and scriptview can't get them back:

- Comments.
- Line breaks (`¬`) and other formatting choices.
- Some choices of words, for example `is equal to` compared with `=`.
- Where a `using terms from` block ends, and where `global` and `use` statements were.

scriptview adds a comment at the top of the output to tell you that it decompiled a run-only script.

To test this, the decompiled source is compiled again, and the new bytecode is compared with the original. With `--macos 27` on macOS 27, all 163 macOS scripts and 11,927 of the 12,222 GitHub scripts come back identical.

### Limitations

- Terms from apps that don't ship with macOS print as raw codes, such as `«class pURL»`, even when the app is installed. Scripts from classic Mac OS also get the terms of about 80 classic scripting additions and apps (see [Terminology](docs/applescript/terminology.md)).
- Run-only scripts lose their comments and formatting (see above).
- Run-only scripts from the AppleScript 1.0 beta (`FasdUAS 0.95`) print nothing, because the beta's bytecode isn't decoded.
- A value that was worked out when the script was compiled can't be turned back into the code that made it. For example, `property lib : load script …` comes out as the loaded script itself.

## Automator workflows

Give scriptview an Automator workflow (`.workflow`) or an application that Automator made (`.app`), and it lists the workflow's actions, in order. Under each Run AppleScript, Run JavaScript, and Run Shell Script action, it prints the script. For a shell script it also gives the shell and how the script takes its input. Automator keeps these scripts as plain text, so they print exactly as their authors wrote them.

Under each other action, it prints the action's settings, by the names that Automator saves them under, such as the folder that Copy Finder Items copies to. An action's line also says when the action is disabled, ignores its input, or shows when the workflow runs. The workflow's variables come first, and where an action refers to a variable, it prints the variable's name.

```
-- Automator Quick Action

-- 1. Get Specified Finder Items
--    fileNames:
--      ~/Pictures/Two.jpg

-- 2. Copy Finder Items (ignores input)
--    replaceExisting: true
--    toDirectory: ~/Pictures/Out

-- 3. Run Shell Script (shell: /bin/zsh, pass input: as arguments)
for f in "$@"
do
	echo "$f"
done
```

Action names print in the language of the Mac that saved the workflow, such as `AppleScript ausführen`.

scriptview was tested on 3,647 workflows from 1,759 public GitHub repositories, and its listings all match a separate reading of the same files. See [Automator workflow format](docs/automator/format.md).

## Shortcuts

Give scriptview a shortcut from Apple's Shortcuts app (`.shortcut`), and it lists the shortcut's actions, in order, with each action's settings under it, as for an Automator workflow. The actions inside an If, Repeat, or Choose from Menu block are indented. Variables print in braces, such as `{Contents of URL}` or `{Shortcut Input.Name}`. Under each Run AppleScript, Run JavaScript for Mac Automation, Run Shell Script, and Run Script Over SSH action, it prints the script.

```
-- Shortcut

-- 1. Text
--    CustomOutputName: Folder
--    WFTextActionText: ~/Desktop

-- 2. If
--    WFCondition: 100
--    WFInput: {Folder}

--   3. Run Shell Script
--      InputMode: as arguments
--      Shell: /bin/zsh
ls "{Folder}"

-- 4. End If
```

It reads signed shortcuts, which Shortcuts makes when you share one as a file, and unsigned ones, binary or XML. Built-in actions print by their names in the Shortcuts editor, and actions from apps by their identifiers. See [Shortcut format](docs/shortcuts/format.md).

## HyperCard stacks

Give scriptview a HyperCard stack, from HyperCard 1.x or 2.x, and it prints every script in it: the stack's, each background's and card's, and each button's and field's. A comment before each script names its object the way HyperTalk refers to it, such as `-- background button "Next" of background "Main"`. HyperCard stores scripts without indentation, so scriptview indents them the way HyperCard's script editor does. When the stack's resource fork is there, the output starts with the names of the stack's external commands and functions (XCMDs and XFCNs), which its scripts call.

From HyperCard 2.2 on, a script can be in AppleScript. scriptview decompiles those scripts, with HyperCard's terms, and marks them `(AppleScript)`.

`scriptview text` prints the text in the stack's fields instead.

A stack can be a plain file, or inside a MacBinary, BinHex, or AppleSingle file. scriptview reads Japanese, Chinese, Korean, and Cyrillic stacks, stacks from HyperCard IIGS, the Apple IIGS version, and the scripts of password-protected ones.

scriptview was tested on 38,879 stacks without a failure. Its indentation matches 99.9% of the lines in 12 listings of scripts that HyperCard wrote out.

## SuperCard projects

SuperCard was a rival to HyperCard, with color, several windows, and its own menus. Give scriptview a SuperCard project, from SuperCard 1.0 to 4.5, and it prints every script in it: the project's, each window's, background's, and card's, each graphic's, button's, and field's, and each menu's and menu item's. As with stacks, a comment names each object, such as `-- card button "OK" of card "Home" of window "Main"`, and the scripts are indented the way HyperCard indents HyperTalk.

It also reads standalone applications built with SuperCard, which carry their project in their data fork, and scripts that their author protected. Standalones from SuperCard 2 can store their scripts tokenized, without their source text: scriptview rebuilds each script from its tokens, without its comments.

`scriptview text` prints the text in the project's fields instead: each card's own fields, and its text in its background's fields. A background field also keeps the text it showed on the card that was open when the project was saved, which can be newer than that card's copy. scriptview prints that text under the background when no card has it.

scriptview reads all 1,283 projects and standalones that could be found. On the first 876 of them, a byte-by-byte scan finds 49,294 distinct scripts, and scriptview prints all but 97 of them. It names the object of 97.6% of the objects' scripts. The rest print under a comment that names their card or background but not their object.

## How it works

A compiled script is a serialized graph of objects. It holds a syntax tree, with flags that record how you wrote each part, and the bytecode that the AppleScript virtual machine runs. scriptview reads the syntax tree and prints it back as source. For run-only scripts it simulates the virtual machine's stack to rebuild a syntax tree from the bytecode.

The code is in `internal`:

- `scpt` reads compiled AppleScript and JavaScript for Automation scripts.
- `automator` reads Automator workflows.
- `shortcuts` reads shortcuts, `lzfse` decompresses the LZFSE in signed ones, and `plist` reads property lists, XML and binary.
- `classic` reads the files of classic Mac OS: resource forks, and the AppleSingle, AppleDouble, MacBinary, and BinHex wrappers that carry them on other systems.
- `hypercard` reads HyperCard stacks: their scripts, buttons, fields, and field text.
- `supercard` reads SuperCard projects: their scripts and field text.
- `hfs` reads classic Mac disk images and the HFS and HFS+ volumes on them.
- `mactext` decodes the classic Mac text encodings, such as Mac Roman and Mac Japanese, and tells which one a file uses.

Inside `scpt`:

- `objects.go` and `parse.go` read the object graph.
- `stmt.go`, `expr.go`, and `scope.go` print the syntax tree.
- `bytecode.go` and the `bc*.go` files disassemble and decompile bytecode.
- `terms.tsv` holds the terminology of AppleScript, Standard Additions, and the apps that ship with macOS. `tools/genterms` makes it from the dictionaries on a Mac.

## Notes

The [docs](docs/README.md) folder is a reference for the formats. For AppleScript: the file layout, the syntax tree, every opcode of the bytecode, terminology, how often each structure occurs in real scripts, and the rules of `osadecompile`'s printer. For Automator: where a workflow keeps its actions, settings, variables, and scripts. For Shortcuts: the signed container, the archive, and the actions and their values. For HyperCard and SuperCard: the blocks of a stack or project file, and where the scripts and field text are.

## Tests

```sh
go test ./...
```

The tests compare scriptview's output with `osadecompile` output saved on a Mac. The test scripts are in `testdata/scripts`. To add a test, put a new `.applescript` file there and run this on a Mac:

```sh
go run ./tools/genscripts
```

This compiles each script into `testdata/scpt` and saves the `osadecompile` output in `testdata/expected`.

To compare scriptview with `osadecompile` on your own set of scripts, use `tools/corpus/compare.py`. The instructions are at the top of the file.

## How this was made

Claude, an AI model, wrote most of the code and the notes. A human directed the work, reviewed it, and pushed back when it was wrong.

## License

MIT. See [LICENSE](LICENSE).
