# diskreport

Find out where disk space actually went, explore it as a tree, and compare
snapshots taken before and after a cleanup.

```
diskreport scan    [flags] <path>              measure a tree, write a JSON snapshot
diskreport tree    [flags] [path]              interactive expandable tree view
diskreport report  [flags] <snapshot.json>     print a saved snapshot as a tree
diskreport compare [flags] <before> <after>    diff two snapshots
```

## Install

```bash
git clone git@github.com:sergio-m/diskreport.git
cd diskreport
go build -o diskreport .
```

Or install straight from the module path:

```bash
go install github.com/sergio-m/diskreport@latest
```

## Measuring

```bash
diskreport scan ~/Library
```

Prints the total, file and directory counts, and the largest entries, and writes
`diskreport-Library-20261217-102439.json` in the current directory. Use `-o` to
choose the path, `-o -` to stream JSON to stdout, or `--no-save` to skip the file.

The summary also reports the volume holding the scan root: total size, space
used with a percentage, and space free. That is the whole filesystem, not just
the scanned subtree, so it answers "how full is this drive" alongside "what is
using the space". The same numbers are stored in the snapshot under `volume`
(`total`, `used`, `free`, `avail`) and printed by `report`.

Sizes are **allocated disk space** (blocks on the volume), which is what fills a
drive. `--apparent` measures file length instead; the difference matters for
sparse files, APFS clones and many small files.

Other scan flags:

| flag | meaning |
| --- | --- |
| `--one-fs` | stay on the filesystem of the scan root, skipping mount points |
| `--exclude <glob>` | skip entries by name, repeatable: `--exclude .git --exclude '*.iso'` |
| `--workers <n>` | concurrent directory walkers, default 4x CPUs |
| `--quiet` | no progress line on stderr |

Hardlinks are counted once, symlinks are not followed, and unreadable
directories are recorded as errors instead of aborting the scan.

## Exploring the tree

```bash
diskreport tree ~/Library
diskreport tree --from diskreport-Library-20261217-102439.json
```

| key | action |
| --- | --- |
| `↑`/`k`, `↓`/`j` | move selection |
| `→`/`l`/`enter` | expand a directory; press again to step into it |
| `←`/`h` | collapse a directory; press again to jump to its parent |
| `E` / `C` | expand all / collapse all |
| `s` | cycle sort: size, name, count |
| `/` | filter by name, `esc` clears |
| `g` / `G` | jump to top / bottom |
| `pgup` / `pgdown` | page |
| `?` | help |
| `q` | quit |

`--min 10MB` hides everything smaller, which is the fastest way to see what is
worth deleting. When stdout is not a terminal the tree falls back to the static
report, so it still works in scripts and pipes.

## Static report

```bash
diskreport report snapshot.json --depth 2 --min 100MB --top 20
```

Prints the tree with box-drawing connectors, then three ranked sections:

- **largest folders** — biggest directories anywhere in the tree, contents
  included. A folder that is essentially all of an already-listed parent is
  skipped, so `Caches/` does not repeat as `Caches/blob/`.
- **largest files** — biggest individual files, with long paths shortened from
  the left so the identifying tail stays visible.
- **cleanup candidates** — paths whose names usually hold disposable data,
  ranked by size, with the total reclaimable at the top.

`--depth` controls how many levels the tree prints, `--min` hides small entries,
and `--top` sizes each ranked section.

### Cleanup candidates

Matching is by entry name, case-insensitive:

| kind | names |
| --- | --- |
| cache | `cache`, `caches`, `.cache` |
| temp | `tmp`, `temp` |
| logs | `log`, `logs` |
| trash | `.trash`, `.trashes` |
| downloads | `downloads` |
| build artifacts | `node_modules`, `target`, `build`, `dist`, `out`, `.gradle`, `.next`, `.nuxt`, `__pycache__`, `.pytest_cache`, `deriveddata`, `.terraform` |
| environment | `.venv`, `venv` |
| package cache | `.npm`, `.yarn`, `.pnpm-store`, `.cargo`, `.m2` |
| disposable file | any file ending in `.log`, `.tmp`, `.temp`, `.bak`, `.old`, `.dmg`, `.iso`, `.pkg` |

A match nested inside another match is dropped, so a cache directory is listed
once instead of once per file inside it. These are suggestions, not a delete
list — a directory called `cache` can still hold something you want, so review
before removing. Nothing in this tool deletes anything.

## Comparing before and after a cleanup

```bash
diskreport scan ~/Library -o before.json
# ... delete things ...
diskreport scan ~/Library -o after.json
diskreport compare before.json after.json
```

```
before  /Users/sam/Library  2026-12-17 10:23  412.3 GiB
after   /Users/sam/Library  2026-12-17 10:41  380.1 GiB
delta   -32.2 GiB  (freed 34.0 GiB, added 1.8 GiB)
paths   new 12, removed 340

freed
      -32.0 GiB  Caches/
grown
      +800.0 MiB  Logs/
```

`freed` and `added` are summed over top-level entries so nothing is counted
twice, and `freed - added` always equals the net delta. Nested paths are
suppressed in the rankings: a removed directory is listed once, not once per
file inside it.

`--json` emits the full diff, including every changed path, for scripting:

```bash
diskreport compare before.json after.json --json | jq '.changes[:5]'
```

## Snapshot format

One JSON document, format version 1, with the root path, timestamp, totals and
the full tree. Each node carries `size` (apparent), `disk` (allocated), `files`,
`dirs`, and `children`. Paths in the tree are relative to the root, so snapshots
of the same tree taken at different times line up path for path.

Snapshots are plain JSON and can get large on big trees — roughly 240 bytes per
entry, so a 700k-file tree is about 170 MB. Keep them out of git.

## Layout

```
main.go                 CLI, flags, output formatting
internal/model          tree, snapshot, JSON load/save, sorting
internal/scan           parallel walker, block accounting, hardlink dedup
internal/tui            bubbletea expandable tree
internal/report         static tree printer, ranked sections, cleanup candidates
internal/compare        snapshot diff
internal/format         byte and count formatting, size flag parsing
```

## Tests

```bash
go test ./...
```
# diskreport
