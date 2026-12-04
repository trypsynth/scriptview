# Shortcut format

A shortcut from Apple's Shortcuts app is a property list. Apple doesn't document it. This page comes from shortcuts that `shortcuts sign` made on macOS 27, the shortcuts in the test corpus (see [Testing](#testing)), and Apple's open-source LZFSE code.

## The file

A `.shortcut` file comes in three forms:

| Form | Starts with | Made by |
| --- | --- | --- |
| Signed | `AEA1` | Shortcuts on iOS 15, macOS 12, and later, when you share a shortcut as a file, and `shortcuts sign` |
| Binary property list | `bplist00` | Shortcuts before iOS 15, and Workflow, the app it grew from, as a `.wflow` file |
| XML property list | `<?xml` | people who keep their shortcuts in Git, with `plutil -convert xml1` |

Shortcuts opens all three.

### Signed shortcuts

A signed shortcut is an Apple Encrypted Archive with profile 0, `hkdf_sha256_hmac__none__ecdsa_p256`: it's signed, but not encrypted. All numbers are little-endian.

| Offset | Size | Value |
| --- | --- | --- |
| 0 | 4 | `AEA1` |
| 4 | 3 | the profile: 0 |
| 7 | 1 | the scrypt strength: 0 |
| 8 | 4 | the size of the authentication data |
| 12 | that size | the authentication data: a binary property list with `SigningCertificateChain`, an array of DER certificates |

Then come the signature, 128 bytes, a random key, 32, a salt, 32, the root header's HMAC, 32, the root header, 48, and the first cluster's HMAC, 32. The root header:

| Offset | Size | Value |
| --- | --- | --- |
| 0 | 8 | the size of the contents |
| 8 | 8 | the size of the whole file |
| 16 | 4 | the size of a segment: 1 MB |
| 20 | 4 | the segments in a cluster: 256 |
| 24 | 1 | the compression: `e` for LZFSE, `-` for none |
| 25 | 1 | the checksum: 0 for none, 1 for Murmur (8 bytes), 2 for SHA-256 (32 bytes) |

The contents follow in clusters. A cluster starts with a header for each of its segments: the segment's size, 4 bytes, its size compressed, 4 bytes, and its checksum. A size of 0 marks a segment that isn't used. Then come the next cluster's HMAC, 32 bytes, an HMAC for each segment, 32 bytes each, and the segments' data. A segment whose compressed size is its size is stored as is. The others are LZFSE streams.

The certificate chain names its signer in its first certificate, by an ID. scriptview doesn't check the signature. The test file in `internal/shortcuts/testdata` has its certificates taken out and its signature zeroed.

### LZFSE

LZFSE is Apple's compression. A stream is a series of blocks, each starting with a magic number: `bvx2` and `bvx1` for LZFSE, `bvxn` for LZVN, a simpler format that LZFSE uses for small data, `bvx-` for raw bytes, and `bvx$` at the end. `internal/lzfse` decodes it, following Apple's reference decoder at github.com/lzfse/lzfse, and its comments describe the format.

### The archive

The contents are an Apple Archive, which holds one file, `Shortcut.wflow`, the shortcut's binary property list. An archive is a series of entries, each starting with `AA01` and the size of its header, 2 bytes. The header holds fields, each a key of 3 letters and a subtype: `TYP1`, the entry's type in 1 byte, `F` for a file and `D` for a folder; `PATP`, its path, after its size in 2 bytes; `MOD2`, its permissions; `MTMT`, the time it was changed, 12 bytes; and `DATA`, the size of its data, 2 bytes. The data follows the header.

## The property list

| Key | Value |
| --- | --- |
| `WFWorkflowActions` | an array, one dictionary for each action, in order |
| `WFWorkflowImportQuestions` | the questions that Shortcuts asks when someone adds the shortcut |
| `WFWorkflowClientVersion` | the version of Shortcuts that saved it, such as `2607.0.2` |
| `WFWorkflowMinimumClientVersion` | the oldest version that runs it, such as `900` |
| `WFWorkflowIcon` | its icon: a glyph and a color |
| `WFWorkflowTypes` | where it shows, such as `NCWidget` and `WatchKit` |
| `WFWorkflowInputContentItemClasses` | the types of input it takes |

The shortcut's name isn't in the file. It's the file's name.

### Actions

Each action is a dictionary:

| Key | Value |
| --- | --- |
| `WFWorkflowActionIdentifier` | the action, such as `is.workflow.actions.gettext` for Text. Actions from apps have the app's own identifiers, such as `com.apple.mobilenotes.SharingExtension` |
| `WFWorkflowActionParameters` | its settings |

Most settings have names that start with `WF`, such as `WFTextActionText`. Some settings are common to all actions:

| Key | Value |
| --- | --- |
| `UUID` | the action's ID, by which later actions use its output |
| `CustomOutputName` | the name of its output, if it was renamed |
| `GroupingIdentifier` | for a block: the ID that its parts share |
| `WFControlFlowMode` | for a block: 0 starts it, 1 starts a part in its middle, such as Otherwise or a menu item, and 2 ends it |

The blocks are If (`conditional`), Choose from Menu (`choosefrommenu`), Repeat (`repeat.count`), and Repeat with Each (`repeat.each`). A menu item names its item in `WFMenuItemTitle`, or `WFMenuItem` in older shortcuts.

### Values

A setting can be a plain value, or a dictionary with `WFSerializationType` and `Value`:

| `WFSerializationType` | `Value` |
| --- | --- |
| `WFTextTokenString` | text with variables in it: `string`, where each variable is U+FFFC, and `attachmentsByRange`, the variable at each place, by its range in UTF-16 code units, such as `{12, 1}` |
| `WFTextTokenAttachment` | one variable |
| `WFDictionaryFieldValue` | a dictionary: `WFDictionaryFieldValueItems`, an array of items, each with `WFKey`, `WFValue`, and `WFItemType`. A dictionary in a dictionary is wrapped twice |
| `WFNumberSubstitutableState`, `WFQuantityFieldValue`, `WFArrayParameterState`, and others | a number, a magnitude and a unit, a list, and so on |

If's input is a dictionary with `Type: Variable` and `Variable`, a `WFTextTokenAttachment`.

A variable is a dictionary with `Type`:

| `Type` | The variable |
| --- | --- |
| `ActionOutput` | an action's output: `OutputName`, and the action's `OutputUUID` |
| `Variable` | a variable: `VariableName`. Repeat Item is a variable too |
| `ExtensionInput` | the shortcut's input |
| `Clipboard`, `CurrentDate`, `Ask`, `DeviceDetails` | the clipboard, the current date, Ask Each Time, and Device Details |

`Aggrandizements` lists what is done to the variable: `WFPropertyVariableAggrandizement` takes a property, `PropertyName`; `WFDictionaryValueVariableAggrandizement` takes a value of a dictionary, `DictionaryKey`; `WFCoercionVariableAggrandizement` takes the variable as a type, `CoercionItemClass`, such as `WFStringContentItem` for Text; and `WFDateFormatVariableAggrandizement` formats a date.

### Script actions

| Action | Identifier | The script | Other settings |
| --- | --- | --- | --- |
| Run AppleScript | `runapplescript` | `Script` | |
| Run JavaScript for Mac Automation | `runjavascriptforautomation` | `Script` | |
| Run Shell Script | `runshellscript` | `Script` | `Shell`, and `InputMode`: `to stdin` or `as arguments` |
| Run Script Over SSH | `runsshscript` | `WFSSHScript` | `WFSSHHost`, `WFSSHUser`, and others |

Older shortcuts, and ones written by hand, use other keys, such as `WFShellScriptActionScript` and `WFShell`. A script can have variables in it, as a `WFTextTokenString`.

## How scriptview prints a shortcut

scriptview prints a comment line, `-- Shortcut`, then the import questions, then a numbered comment line for each action. An action is named the way the Shortcuts editor names it in English, such as `Get Dictionary Value`. The names come from a table in `internal/shortcuts/names.go`, and each is one that macOS 27's own strings use for an action. An action that isn't in the table, such as one from an app, prints by its identifier. The actions inside a block are indented, two spaces for each level, and a block's parts print as `If`, `Otherwise`, `End If`, `Menu Item: Name`, and so on.

Under each action come its settings, one comment line each, in the order of their names: `key: value`, as for Automator. `UUID`, `GroupingIdentifier`, and `WFControlFlowMode` are left out. Text with variables prints each variable in braces: `{Contents of URL}`, `{Shortcut Input}`, `{Repeat Item.Name}`, `{Dictionary[key]}`, or `{Text as Number}`. A dictionary prints its keys and values on the lines after its name, indented.

The script of a Run AppleScript, Run JavaScript for Mac Automation, Run Shell Script, or Run Script Over SSH action prints after the action's other settings, as it is, with its variables in braces.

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

With `-o`, a shortcut's result goes in a `.txt` file, such as `Backup.shortcut.txt`.

## Testing

The corpus is the shortcuts in public repositories on GitHub. `tools/corpus/collect_shortcuts.py` collects them, and `tools/corpus/check_shortcuts.py` checks scriptview against them. The check reads each file on its own: Python's `plistlib` reads the property list, and for a signed shortcut, the check takes the archive out of its container and has `compression_tool` decompress it. It builds the listing that scriptview should print, and compares the two. The corpus has 2,049 shortcuts from 275 repositories: 1,187 signed, 572 binary, and 290 XML. All of them match. One more file is signed but its contents are broken; it's test data from another project, and scriptview and the check both reject it.

`internal/lzfse` was checked against `compression_tool` on 438 files, from 100 bytes to 2.5 MB, and `internal/plist`'s binary reader against `plistlib` on the 2,251 binary property lists in `/System/Library` and `/usr/share`.
