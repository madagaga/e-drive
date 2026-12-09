# ADR 0003: Duplicate detection (fingerprints, groups, decisions) and `lukechampine.com/blake3`

Status: accepted (L4). Context: duplicate and near-duplicate detection. Constraints: a Raspberry Pi 3 with USB 2 disks (about 30 MB/s), a library
of 100,000+ files over several spaces, no CGO, nothing deleted without the user's decision.

## Decisions

- **Quick hash: xxh3, already a dependency.** `github.com/zeebo/xxh3` (BSD-2-Clause) is already used by the scanner for the
  move-detection fallback (`scan.QuickHash`: xxh3 of the first and last 64 KiB and of the size). The duplicates reuse it
  as is: no new dependency for step 2, and one function to keep correct. It is a pre-filter: it can give false
  positives, never false negatives for identical files.
- **Content hash: BLAKE3, `lukechampine.com/blake3` v1.5.3 (MIT).** Pure Go with assembly for amd64 and a portable
  fallback elsewhere (builds with `CGO_ENABLED=0` on arm64, tested by cross-compilation); its only dependency,
  `klauspost/cpuid`, was already in the module graph. It is used through `io.Writer` on a 128 KiB buffer, so a file is
  never held in memory. BLAKE3 was chosen because it is a cryptographic hash (a collision is not a practical
  concern, unlike xxh3) and faster than SHA-256 on a Pi 3. `zeebo/blake3` (CC0) would do as well. The project's
  "70 %" rule (a library is added only if we use about 70 % of it; otherwise stdlib or a little code of our own) is a
  judgement call here: only the hashing part of the library is used (the Bao verified-streaming and
  XOF parts are not), but the hash itself is exactly what step 3 needs and writing BLAKE3 by hand is out of the question.
- **Only the hash is stored per file, groups are derived.** Fingerprints live in the space databases (`fingerprints`,
  keyed by node uuid like media rows, with the size and mtime of the hashed content as a guard). The groups are
  recomputed in memory from them, by a debounced background round (30 s after a scan) and hourly, and a snapshot is
  swapped atomically. Persisting the groups was rejected: they would be a second copy of the truth to keep consistent
  across per-space databases, trashes, moves, masks and reviews, for a computation that takes under a second per 100,000
  files (measured: 0.8 s for exact groups, 0.9 s for similar ones). Group ids are deterministic (the content hash for
  exact groups, a digest of the members for similar ones), so links and open pages survive a recomputation; the snapshot
  is lost on restart and rebuilt by the first round, which hashes nothing since the fingerprints are stored.
- **Memory**: the round keeps a map of the sizes that are shared (`size -> 2-saturating counter`), then of the shared
  quick hashes, and for the grouping the key of a file is its size and the first 128 bits of its content hash (24 bytes);
  exact groups are built in two passes, so the retained memory is that of the duplicates only (5 MiB for 15,000 groups).
  The similar search keeps one 56-byte record per picture and four compressed band indexes (counting sort, no maps); a
  band value shared by more than 2,000 pictures is skipped and one picture is compared with at most 20,000 others, so
  degenerate hashes (flat images) cannot make it quadratic.
- **Small files**: files under 1 KiB never form groups (`DefaultMinSize`): empty files and stubs are everywhere, would
  bury the real groups and free nothing.
- **Safety of the actions**: the user's choice is applied only after the files were read again and still have the hash of
  the group (the group is the analysis, the disk is the truth); at least one verified file is kept; nothing leaves the
  space root (the existing trash is used, which refuses read-only, offline and suspended spaces). Hide and Archive are
  columns of the node row (`masked_at`, `archived_at`) rather than tables so that every listing can filter with its own
  query and the marks follow renames, external moves and rescans.
- **Reviews** ("keep all, don't remind me") are the member sets, in the system database: a group is hidden when all its
  members belong to one review. A smaller group (a copy was deleted) stays hidden, a new identical file brings it back,
  so "don't remind me" covers the files that were reviewed, never a new copy. Rows are not cleaned when files disappear (a few bytes each).
- **Suggested original**: in an album or a favourite first, then highest resolution, most complete metadata, oldest,
  shortest path. The album is one of the criteria with no prescribed order; it comes first because trashing a copy
  that is in an album or a favourite drops that link (the favourite is deleted with the node row), whereas the other
  criteria only choose between equivalent files. For byte-identical copies resolution and metadata tie, so the oldest
  and then the shortest path decide; a test pins the order.

## Consequences

- A first round over a large new library reads, for each shared size, 128 KiB per file and, for each shared quick hash,
  the whole file: on USB 2 that is hours of low-priority background work, reported as `pending_fingerprints` in the
  summary, and stopped as soon as the space goes offline.
- The hourly round is a full recomputation of the groups; if it ever matters, the exact groups can be made incremental
  per size class without changing the stores.
