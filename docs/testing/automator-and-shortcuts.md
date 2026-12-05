# Testing Automator and Shortcuts

Workflows and shortcuts are property lists, which other tools read too. So each check reads every file in the [corpus](corpora.md#automator-and-shortcuts) a second way, outside scriptview, builds the listing that scriptview should print, and compares the two.

## Workflows

`tools/corpus/check_workflows.py` reads each workflow with Python's `plistlib`, and builds the listing, with each action's settings and the workflow's variables. All 3,647 that `plistlib` can read match, including three with raw control characters, which the check restores the same way.

The other 13 of the 3,660 aren't well-formed XML. Most are hand-edited workflows with a bare `&` or `<`, a NUL, or a bad integer: scriptview prints nine of them, but the check can't verify them. Three are templates or broken files, which scriptview reports as errors. One is a symbolic link that GitHub stores as text.

## Shortcuts

`tools/corpus/check_shortcuts.py` reads each shortcut on its own: `plistlib` reads the property list, and for a signed shortcut, the check takes the archive out of its container and has `compression_tool` decompress it. All 2,049 shortcuts match. One more file is signed but its contents are broken; it's test data from another project, and scriptview and the check both reject it.

`internal/lzfse` was checked against `compression_tool` on 438 files, from 100 bytes to 2.5 MB, and `internal/plist`'s binary reader against `plistlib` on the 2,251 binary property lists in `/System/Library` and `/usr/share`.
