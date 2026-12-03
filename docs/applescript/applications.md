# Applications

When you write `tell application "Safari"`, the compiler doesn't store the name `Safari`. It finds the app and stores an alias record, a small binary record that describes where the file is. `osadecompile` reads the alias back and decides how to show the app.

## The alias record

An alias record is a classic Mac OS format. scriptview uses these parts of it:

- The file name, such as `Safari.app`, as a Pascal string at offset 50.
- A list of tagged items, starting at offset 150. Each item has a 16-bit tag, a 16-bit length, and the data. Tag -1 ends the list.

- Tag 2: the HFS path, with colons, such as `Macintosh HD:Applications:Safari.app`.
- Tag 14: the file name in UTF-16.
- Tag 15: the volume name in UTF-16.
- Tag 18: the POSIX path, relative to the volume.
- Tag 19: the volume's mount point, such as `/`.

The alias also keeps the file's ID number on the disk, which matters in [Renamed apps](#renamed-apps).

The same record is used for `alias "…"` literals. `osadecompile` prints these as an HFS path with the startup disk's name in front, such as `alias "Macintosh HD:Users:me:Desktop:"`. scriptview takes the path from tag 18 and puts `Macintosh HD:` in front. On a Mac with a renamed startup disk, `osadecompile` prints that disk's name instead.

## How an app is named

`osadecompile` names an app by its display name when it can find the app, and by its file name when it can't:

```applescript
tell application "Safari"
tell application "Firefox.app"
```

The first line found Safari. The second looked for Firefox and didn't find it. The same script prints differently on different Macs.

By default, scriptview prints every app by name, with every dictionary that it has. On a Mac, for an app whose dictionary scriptview doesn't carry, it looks for the app in the folders of applications and then with Spotlight (`mdfind`), and reads its dictionary with `sdef`. It finds an app that `application id "…"` names the same way, by its bundle ID.

With `--macos`, scriptview imitates `osadecompile` on a new install of that version:

- Apps that ship with the version print by name. `tools/genterms` saves the list for macOS 26, and `internal/scpt/macos.go` holds the apps that other versions add or lack.
- Other apps print by file name, and their terms as raw codes, even when scriptview has their dictionary. Xcode isn't part of macOS, so on a new install `osadecompile` prints `application "Xcode.app"` and `«class proj»`.

### Versions

`terms.tsv` lists the apps that ship with each version of macOS, so `--macos` names an app on the versions that have it. For example:

| App | Versions |
| --- | --- |
| System Preferences | 12. macOS 13 to 26 print it as `System Settings`, and macOS 27 as `System Preferences.app`. |
| System Settings | 13 and later |
| Print Center | 14 and later |
| Help Viewer | 14 only |

Two apps don't follow their listing, so `internal/scpt/macos.go` gives their versions: AirDrop, inside Finder, prints by name from macOS 14 on, and SpeechRecognitionServer, inside a private framework, until macOS 26. macOS 27 still has SpeechRecognitionServer, but doesn't find it.

The dictionaries changed too, and `terms.tsv` has each version's terms: Music's `favorited` was `loved` until macOS 13, Font Book's dictionary went away in macOS 13, and macOS 27 no longer finds System Settings by its creator code, so `application id "sprf"` gets raw codes.

The format of date literals changed too: from macOS 14 on, a narrow no-break space (U+202F) comes before `AM` or `PM`. macOS 13 and earlier put a plain space there.

### Renamed apps

Apps that were renamed need special handling:

- `System Preferences` prints as `System Settings`, and `iCal` prints as `Calendar`, because macOS knows the old names.
- `AppleScript Editor`, Script Editor's name in Mac OS X 10.6 to 10.9, gets Script Editor's terms. `osadecompile` prints it as `Script Editor` when it can find the app by its bundle ID. scriptview prints the alias's file name, `AppleScript Editor.app`, because the result depends on what's installed.
- `Address Book` usually prints as `Contacts`. Two scripts in the test corpus printed as `Address Book.app` instead. Their alias records matched the others except for the file ID. The likely explanation is that macOS tried the ID first, and on the test Mac that ID belonged to another file. This can't be predicted without the same disk, so scriptview doesn't try.

## Apps by URL

A script can target a web service: `tell application "http://example.com/soap"`. That application specifier stores an `aprl` URL instead of an alias. These apps have their own small dictionary, with `call soap` and `call xmlrpc`. `file://` URLs appear here too, and print by the app's name.

## Apps by bundle ID

`application id "com.apple.Safari"` stores the bundle ID as text, without an alias. scriptview maps bundle IDs and the older four-character creator codes to apps with the list from `tools/genterms`.
