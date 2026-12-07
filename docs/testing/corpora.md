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
| `classic/stacks-jp`, `classic/stacks-eu`, `classic/stacks-iigs` | Japanese stacks, stacks from European discs, and HyperCard IIGS stacks, from archive.org and an Apple II mirror | `collect_archive_images.py` |
| `classic/supercard` | SuperCard projects and standalones, from discmaster and the Wayback Machine | `collect_discmaster.py`, `collect_supercard_apps.py`, `collect_wayback.py` |
| `classic/scripts` | compiled AppleScripts from before Mac OS X | `collect_discmaster.py` |
| `classic/scripts-loc` | compiled AppleScripts from localized Mac OS discs | `collect_archive_images.py` |
| `classic/lists` | the lists of archive.org items for `collect_archive_images.py`, `run.sh`, which collects them, and `supercard-wayback.txt`, the Wayback Machine's downloads for `collect_wayback.py` | by hand |

Each classic folder has the files in `files`, and `index.jsonl`, which gives where each file came from: the disc or item, and the file's path on it. The folders that `collect_archive_images.py` fills also have `items.txt` and `images.txt`, the items and disk images it has finished, so that a run that stops picks up where it was.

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

### Localized scripts

4,141 compiled AppleScripts from 104 localized Mac OS install and restore discs on archive.org, from System 7.5 to Mac OS 9.2.2, in 18 languages: Japanese, Chinese, Korean, Arabic, Hebrew, Russian, Greek, and European languages. 1,849 of them aren't among the classic scripts from discmaster. They test the encodings that `osadecompile` reads as Mac Roman, and the localized names of folders and applications.

```
go build -o /tmp/hfsextract ./tools/corpus/hfsextract
python3 tools/corpus/collect_archive_images.py /tmp/hfsextract @$HOME/scriptview-corpus/classic/lists/localized.txt ~/scriptview-corpus/classic/scripts-loc -scpt
```

The Japanese, European, and IIGS stacks are collected the same way, from `japanese.txt`, `european.txt`, and `iigs.txt`, with `-types STAK -stacks`. `lists/run.sh` runs all four, one after another.

## Automator and Shortcuts

- 3,660 workflows from 1,759 public repositories on GitHub, collected by `collect_workflows.py`.
- 2,049 shortcuts from 275 public repositories on GitHub, collected by `collect_shortcuts.py`: 1,187 signed, 572 binary, and 290 XML.

## HyperCard

38,140 distinct stacks:

- 34,565 from discmaster: every distinct stack in its `hypercard` format.
- 5,023 from HyperCard Online, the `hypercardstacks` collection on archive.org, whose items each hold a disk image with a stack. 2,657 of them aren't on discmaster.
- 717 from 25 Japanese discs and floppies on archive.org, such as JHUG 94 Vol. 3 and *Hyper Best*. 654 of them aren't in the sets above.
- 481 from 12 European magazine discs on archive.org, such as the French Maxi Mac. 22 of them aren't in the sets above.
- 300 HyperCard IIGS stacks from the Asimov archive's IIGS disks, the European IIGS collection on archive.org, `softwarelibrary_apple_iigs_euro`, and the IIGS System Software beta CD. 242 of them aren't in the sets above.

```
python3 tools/corpus/collect_discmaster.py hypercard ~/scriptview-corpus/classic/stacks
go build -o /tmp/hfsextract ./tools/corpus/hfsextract
python3 tools/corpus/collect_archive_images.py /tmp/hfsextract collection:hypercardstacks ~/scriptview-corpus/classic/stacks-hco -types STAK -stacks
```

`hfsextract` copies the stacks out of each disk image, by their type and by their header, which finds the stacks saved as applications too, then the collector deletes the image. The collector also reads raw CD images, with 2,352-byte sectors, archives that `unar` unpacks, such as StuffIt and Compact Pro, and Apple II ProDOS disks, which it reads itself, for the IIGS stacks.

By format, 28,185 are from HyperCard 2.x, 9,329 from HyperCard 1.x, 549 from HyperCard IIGS, and 77 from other programs, such as Plus.

## SuperCard

1,283 distinct projects and standalones: 1,055 from 191 discmaster discs, and 228 from downloads on SuperCard sites that the Wayback Machine saved, such as incwell.com, yenco.com, and supercard.us. 594 are projects, and 689 standalones. By format, 731 are SuperCard 1 or 2, 41 are from the 2.x trial, and 511 are from SuperCard 3 to 4.5.

```
for t in MDOC MDO3 MDOX MDPX MDTX; do
  python3 tools/corpus/collect_discmaster.py detection=$t ~/scriptview-corpus/classic/supercard MDOC,MDO3,MDOX,MDTX,MDTx
done
python3 tools/corpus/collect_supercard_apps.py ~/scriptview-corpus/classic/supercard
go build -o /tmp/hfsextract ./tools/corpus/hfsextract
python3 -I tools/corpus/collect_wayback.py /tmp/hfsextract ~/scriptview-corpus/classic/lists/supercard-wayback.txt \
  ~/scriptview-corpus/classic/supercard ~/scriptview-corpus/tmp-wayback
```

discmaster's search by detection finds text, so the first commands keep only the files of SuperCard's file types. The standalones are applications with any creator, so the second command reads the first 160 bytes of every application on the discs that have projects, and takes the ones whose data fork starts with a project's header. The folder also has 587 files that aren't projects: resource forks that discmaster lists on their own, 41 files from Mac3D, which uses the `MDOC` type, and other programs' data files. scriptview must turn them all away.

`collect_wayback.py` downloads the files that `supercard-wayback.txt` lists, 453 of them, from the Wayback Machine, one at a time, unpacks them with unar, and keeps the projects and standalones in them as MacBinary, with their resource forks. The list came from the Wayback Machine's CDX search for archives and disk images on SuperCard vendors' and users' sites, and on the sites that their links pages named. Some downloads gave nothing: the installers of SuperCard 3 to 4.5, in Installer VISE packages, which unar doesn't read; archives split into parts, some of them missing; and captures that the Wayback Machine cut off at about 1 MB.

## Missing

The corpora were first collected on another disk, which is gone. They were collected again in December 2026, and these parts of the first ones are still missing:

- About 550 Japanese stacks. JHUG CD-ROM '96 isn't on archive.org or discmaster, and some Japanese stacks on archive.org are in split self-extracting archives, or on PC-98 floppies, which the collector doesn't read.
- About 30 stacks from European magazine discs.
- About 180 HyperCard IIGS stacks. The first set had 724, and this one has 549.
- About 2,000 classic scripts from localized discs. The first set had 3,900 from 63 disc images, and this one has 1,849 from 104 discs, without the scripts already in the classic set.
