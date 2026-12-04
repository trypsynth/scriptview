# Automator workflow format

Automator saves a workflow as a property list named `document.wflow`. Apple doesn't document its layout. This page comes from reading the 2,344 workflows in the test corpus (see [Testing](#testing)) and the ones that ship with macOS.

## Where the file is

| Saved as | Path of the workflow file |
| --- | --- |
| Workflow, Quick Action, Folder Action, and the others | `Name.workflow/Contents/document.wflow` |
| Application | `Name.app/Contents/document.wflow` |
| Older workflows, such as the ones in `/System/Library/Services` | `Name.workflow/Contents/Resources/document.wflow` |

In the corpus, 543 of the files are in applications and 14 are in `Contents/Resources`.

## The property list

Every workflow in the corpus is an XML property list. None is binary. Automator writes the keys of each dictionary in sorted order, so the top level starts with these keys:

| Key | Value |
| --- | --- |
| `AMApplicationBuild` | Automator's build, such as `523` |
| `AMApplicationVersion` | Automator's version, such as `2.10` |
| `AMDocumentVersion` | `2` in 2,321 files, `1` in 15 |
| `actions` | an array, one item for each action, in order |
| `connectors` | how the actions connect |
| `workflowMetaData` | a dictionary, with the workflow's kind in `workflowTypeIdentifier` |

Some authors remove the `AM` keys by hand. scriptview recognizes a workflow by an `AM` key in its first kilobyte, or by the `actions` and `workflowMetaData` keys anywhere in the file.

### Kinds

| `workflowTypeIdentifier` | Kind | Files |
| --- | --- | --- |
| `com.apple.Automator.servicesMenu` | Quick Action (called a Service before macOS 10.14) | 1,510 |
| `com.apple.Automator.application` | Application | 543 |
| `com.apple.Automator.workflow` | Workflow | 219 |
| `com.apple.Automator.folderAction` | Folder Action | 30 |
| `com.apple.Automator.printPlugin` | Print Plugin | 7 |
| `com.apple.Automator.iCalAlarm` | Calendar Alarm | 2 |
| `com.apple.Automator.quickAction` | Quick Action | 1 |
| `com.apple.Automator.imageCapture` | Image Capture Plugin | 1 |
| none, or one that scriptview doesn't know | Workflow | 31 |

Two files write an identifier in lowercase, such as `folderaction`, so scriptview compares the identifiers without case. It also knows `imageCapturePlugin`, `calendarAlarm`, and `dictation`. These are inferred names that the corpus doesn't have.

### Actions

Each item of `actions` is a dictionary with an `action` key. Its value describes the action:

| Key | Value |
| --- | --- |
| `ActionName` | the action's name, in the language of the Mac that saved the workflow, such as `Run AppleScript` or `AppleScript ausführen` |
| `BundleIdentifier` | the action's bundle, such as `com.apple.Automator.RunScript` |
| `ActionParameters` | the settings of the action |
| `Disabled` | `true` when the action is turned off, so the workflow skips it |
| `IgnoresInput` | `true` when the action ignores the result of the action before it |
| `ShowWhenRun` | `true` when the action shows its settings when the workflow runs, so that the user can change them |
| `AMActionVersion`, `AMAccepts`, `AMProvides`, and others | the action's version, its input and output types, and how Automator shows it |

The item around `action` also has `isViewVisible`, whether the action is expanded in Automator's window.

## Script actions

Three actions run a script that the workflow holds as plain text. None of them holds a compiled script, so there is nothing to decompile.

| Action | `BundleIdentifier` | The script | Other settings |
| --- | --- | --- | --- |
| Run AppleScript | `com.apple.Automator.RunScript` | `source` | none |
| Run JavaScript | `com.apple.Automator.RunJavaScript` | `source` | none |
| Run Shell Script | `com.apple.RunShellScript` | `COMMAND_STRING` | `shell`, and `inputMethod`: 0 passes the input to stdin, 1 as arguments |

Run Shell Script also has an empty `source` parameter. Its bundle identifier is `com.apple.RunShellScript` in 1,370 actions, but some hand-made workflows use another, such as `com.apple.automator.shellscript`, or none. So scriptview takes any action with a `COMMAND_STRING` to be a shell script.

In the corpus, 2,562 actions hold a script: 1,092 Run AppleScript, 92 Run JavaScript, and 1,378 Run Shell Script. The shell scripts run in `/bin/bash` 770 times, `/bin/zsh` 452 times, `/bin/sh` 56 times, and also in Python, Ruby, and Perl.

## Other actions' settings

Other actions keep their settings in `ActionParameters` too, under names that Automator's window doesn't show, such as `toDirectory` and `replaceExisting` for Copy Finder Items. The values are strings, numbers, booleans, dates, lists, and dictionaries. A choice from a pop-up menu is a number, such as `renameType`: the menu item's position. Some settings are data: a predicate that Filter Finder Items uses, a recording that Watch Me Do makes (up to 220 KB), and styled text in RTF or RTFD.

An action keeps every setting, even one that its current choices don't use. Rename Finder Items, for one, keeps 22, whichever kind of renaming it does.

## Variables

The top-level `variables` array holds the workflow's variables. Each is a dictionary:

| Key | Value |
| --- | --- |
| `UUID` | the variable's ID, which actions use to refer to it |
| `identifier` | its kind, such as `com.apple.Automator.Variable.Storage` |
| `name` | its name. Some kinds, such as Current Day and Home Folder, have none, and Automator shows the kind's name |
| `value` | its setting, for some kinds: a path, a date format such as `dd/MM/yyyy`, or text. Text can be an array of strings |

Get Value of Variable and Set Value of Variable name their variable by its UUID, in `variableUUID`. A text setting refers to a variable with `$(UUID)`, such as `$(4F38E4AA-…)/Out`.

Two kinds of variable hold a script. The value of an AppleScript variable is its script, and the value of a Shell Script variable is its shell, then a line break, then its script.

## Files that break the rules

- Automator writes control characters that XML doesn't allow, such as U+0010 in a title, as raw bytes. A strict XML parser refuses such a file, so scriptview hides them before it parses the file and restores them in the text.
- Hand-written files can have a bare `&` or `<`, an `<integer>` that holds `2.10` or a placeholder, or no `AM` keys. scriptview reads these as their authors meant, except a bare `<` followed by a letter, which it can't tell from a tag.
- Some repositories hold templates, with `<%= command %>` in place of a value. These aren't workflows, and scriptview reports an error.

## How scriptview prints a workflow

scriptview prints a comment line with the workflow's kind, then a comment line for each variable, then a numbered comment line for each action. Under each script action and script variable it prints the script. A shell script's line also gives its shell and how it takes its input. An action's line ends with `disabled`, `ignores input`, or `shows when run` in parentheses when those are set.

Under each other action, scriptview prints its settings, one comment line each, in the order of their names: `key: value`. A list or dictionary prints its items on the lines after its name, indented, and text with line breaks continues on indented lines. Data prints as its size, such as `(17889 bytes of data)`, and dates as they're saved, such as `2010-05-09T22:54:41Z`. Empty text, lists, and dictionaries are left out. A variable's UUID prints as its name: `variableUUID` becomes `variable: files`, and `$(UUID)` becomes `$(files)`.

A blank line separates two actions when either one has more than its own line.

```
-- Automator Workflow

-- Variable "files" (Storage)
-- Variable "Output" (Path): ~/Pictures

-- Variable "Today" (Shell Script, shell: /bin/bash)
date +%F

-- 1. Get Specified Finder Items (shows when run)
--    fileNames:
--      /Library/Desktop Pictures/Abstract.jpg
--      ~/Pictures/Two.jpg

-- 2. Copy Finder Items (ignores input)
--    replaceExisting: true
--    toDirectory: $(Output)/Out

-- 3. Set Value of Variable
--    variable: files

-- 4. Run Shell Script (shell: /bin/zsh, pass input: as arguments, disabled)
ls "$@"
```

With `-o`, a workflow's result goes in a `.txt` file named after its bundle, such as `Rename.workflow.txt`.

## Testing

The corpus is 2,344 workflows from 1,193 public repositories on GitHub. `tools/corpus/collect_workflows.py` collects them, and `tools/corpus/check_workflows.py` checks scriptview against them. The check reads each file again with Python's `plistlib`, a separate reader, builds the listing that scriptview should print, and compares the two. All 2,344 match, including one with a raw control character, which the check restores the same way.

Since the check builds each action's settings and the workflow's variables too, it has run on 2,166 workflows, collected again from GitHub: all match.

The corpus has 9 more files that `plistlib` can't read. Six are hand-edited workflows with a bare `&` or `<` or a bad integer, which scriptview prints but the check can't verify. Two are templates, which scriptview reports as errors. One is a symbolic link that GitHub stores as text.
