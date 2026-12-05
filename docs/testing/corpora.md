# Corpora

scriptview is tested on large sets of real files, as well as the synthetic files in the repository. The real files belong to their authors, so they aren't in the repository: the tools in `tools/corpus` collect them into a folder outside it, such as `~/scriptview-corpus`. This page lists each set, where it comes from, the tool that collects it, and its size as last collected, in December 2026.

Every collector picks up where it stopped when run again, and names each file by the first 12 hex digits of its SHA-1 hash, which removes duplicates.

## The corpus folder

| Folder | What it holds | Made by |
| --- | --- | --- |
| `files`, `compiled`, `list.txt`, `list-clean.txt`, `sources.txt`, `repos.jsonl` | the AppleScripts from GitHub: the downloaded files by repository, the sources compiled on the Mac, and the lists of distinct files | `collect_scripts.py` |
| `versions/<version>` | for each version of macOS, from `monterey` to `macos27`: `osadecompile`'s output and `osacompile`'s results on the GitHub scripts, and the version's terms | `versions.py`, `osacapture` |
| `workflows` | Automator workflows from GitHub | `collect_workflows.py` |
| `shortcuts` | shortcuts from GitHub | `collect_shortcuts.py` |
| `classic/stacks` | HyperCard stacks from discmaster | `collect_discmaster.py` |
| `classic/stacks-hco` | HyperCard stacks from HyperCard Online | `collect_archive_images.py` |
| `classic/supercard` | SuperCard projects and standalones | `collect_discmaster.py`, `collect_supercard_apps.py` |
| `classic/scripts` | compiled AppleScripts from before Mac OS X | `collect_discmaster.py` |

Each classic folder has the files in `files`, and `index.jsonl`, which gives where each file came from: the disc or item, and the file's path on it.

## AppleScript

### GitHub

The scripts in the 4,535 repositories that GitHub lists as AppleScript, found with `gh search repos --language=AppleScript`, with one search for each year of creation, since a search returns at most 1,000 results. The `.applescript` files are compiled on the Mac, and the `.scpt` files that the repositories contain are added. With duplicates removed, the set has 14,878 files, of which 2,621 are plain text saved as `.scpt`.

```
python3 tools/corpus/collect_scripts.py ~/scriptview-corpus --skip OWNER/REPO ...
```

Two repositories that collect AppleScript malware are left out with `--skip`: the macOS malware scanner flags their files, and they add nothing that the other scripts don't cover.

### macOS

The compiled scripts that ship with macOS, in `/Library/Scripts` and `/System/Library`. macOS 26 has 163. They need no collecting.

### Apple's discs of 1993 and 1994

Through archive.org mirrors:

- The AppleScript Developer's Toolkit, with 48 scripts.
- The Developer CD Series, from October 1993 to May 1994.
- *AppleScript: The Beta Release*, with AppleScript 1.0b1.
- The floppies of *The Tao of AppleScript*, second edition, with AppleScript 1.1.

Apart from the Toolkit, these discs hold 117 different AppleScript 1.0 scripts, 33 classic scripts from AppleScript 1.1, and 26 from the beta. 64 of the AppleScript 1.0 scripts are run-only: the speech rules that ship with PlainTalk. The rest are sample scripts that came with AppleScript, and scripts that came with other programs, such as JPEGView. The beta CD also has plain-text copies of 16 of its 26 compiled scripts.

### Classic scripts

48,624 compiled AppleScripts from before Mac OS X, from discmaster.textfiles.com, which lists the files on thousands of disc images by format. Its `appleScriptCompiled` format holds the scripts that discmaster takes out of resource forks.

```
python3 tools/corpus/collect_discmaster.py appleScriptCompiled ~/scriptview-corpus/classic/scripts
```

## Automator and Shortcuts

- 3,660 workflows from 1,759 public repositories on GitHub, collected by `collect_workflows.py`.
- 2,049 shortcuts from 275 public repositories on GitHub, collected by `collect_shortcuts.py`: 1,187 signed, 572 binary, and 290 XML.

## HyperCard

37,222 distinct stacks:

- 34,565 from discmaster: every distinct stack in its `hypercard` format.
- 5,023 from HyperCard Online, the `hypercardstacks` collection on archive.org, whose items each hold a disk image with a stack. 2,657 of them aren't on discmaster.

```
python3 tools/corpus/collect_discmaster.py hypercard ~/scriptview-corpus/classic/stacks
go build -o /tmp/hfsextract ./tools/corpus/hfsextract
python3 tools/corpus/collect_archive_images.py /tmp/hfsextract collection:hypercardstacks ~/scriptview-corpus/classic/stacks-hco -types STAK -stacks
```

`hfsextract` copies the stacks out of each disk image, by their type and by their header, which finds the stacks saved as applications too, then the collector deletes the image.

By format, 27,516 are from HyperCard 2.x, 9,322 from HyperCard 1.x, 307 from HyperCard IIGS, and 77 from other programs, such as Plus.

## SuperCard

1,055 distinct projects and standalones, from 191 discmaster discs: 440 projects, and 615 standalones, 197 of them PowerPC or fat. By format, 728 are SuperCard 1 or 2, 41 are from the 2.x trial, and 286 are from SuperCard 3 to 4.5.

```
for t in MDOC MDO3 MDOX MDPX MDTX; do
  python3 tools/corpus/collect_discmaster.py detection=$t ~/scriptview-corpus/classic/supercard MDOC,MDO3,MDOX,MDTX,MDTx
done
python3 tools/corpus/collect_supercard_apps.py ~/scriptview-corpus/classic/supercard
```

discmaster's search by detection finds text, so the first commands keep only the files of SuperCard's file types. The standalones are applications with any creator, so the second command reads the first 160 bytes of every application on the discs that have projects, and takes the ones whose data fork starts with a project's header. The folder also has 587 files that aren't projects: resource forks that discmaster lists on their own, 41 files from Mac3D, which uses the `MDOC` type, and other programs' data files. scriptview must turn them all away.

## Collecting the rest

The sets in [Missing](#missing) are being collected again from the sources below, with `collect_archive_images.py` and lists of items in `classic/lists` in the corpus folder. The collector reads raw CD images, with 2,352-byte sectors, zip files of disk images, and Apple II ProDOS disks, which it reads itself, for HyperCard IIGS stacks.

- Japanese stacks: JHUG 94 Vol. 3, *Hyper Best*, and other Japanese discs and floppies on archive.org. JHUG CD-ROM '96 isn't on archive.org or discmaster.
- European stacks: magazine discs that discmaster doesn't have, such as the 29 discs of the French Maxi Mac, and Italian, Polish, and Spanish discs.
- HyperCard IIGS stacks: every IIGS disk in the Asimov archive, through its mirror at mirrors.apple2.org.za, the 1,812 disks of the European IIGS collection on archive.org, `softwarelibrary_apple_iigs_euro`, and the IIGS System Software beta CD.
- Classic scripts: about 180 localized Mac OS install and restore CDs on archive.org, in 18 languages.

## Missing

The corpora were first collected on another disk, which is gone. These parts of them haven't been collected again:

- About 1,200 Japanese stacks, from discs such as JHUG 94 Vol. 3 and JHUG CD-ROM '96.
- 54 stacks from European magazine discs.
- About 420 more HyperCard IIGS stacks, from the Asimov archive's FTP mirror, a European IIGS collection, and the Apple IIGS System Software beta CD. The first set had 724.
- About 3,900 classic scripts from 63 localized disc images on archive.org.
- 131 SuperCard projects from the Wayback Machine.
