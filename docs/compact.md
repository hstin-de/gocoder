# Compact database format (v3)

GOCDB003 targets 64-bit Linux. The input is a complete Gocoder v1 database
with a forward index, dense internal document IDs and a balanced KD-tree.
Use the same country and timezone tables when building and serving it.
Conversion preserves existing ranking, alias normalization, coordinate precision
and distance calculations. A conversion cannot recover names missing from the
original index.

## Layout

The first 4096 bytes hold the eight-byte signature, a 32-bit place count, a
32-bit section count, 24 directory entries and a CRC32 over the first 4092
bytes. Each entry holds an absolute 64-bit offset, a 32-bit length and a CRC32
of the section contents. The fields use little-endian encoding and the IEEE CRC
polynomial. Sections start at multiples of 4096 bytes and must each be smaller
than 4 GiB. CRCs detect accidental corruption. Use files from a trusted source.

| Data | Encoding |
| --- | --- |
| Languages | Default name plus up to 15 additional languages |
| IDs | Documents are numbered in OSM ID order. A directory lists each distinct upper 32 bits with its first document, a column holds the lower 32 bits |
| Score | One 16-bit score per document from static rank and population |
| Names | One offset per document into records that hold a language mask, the base name and differing translations. Identical records are stored once |
| Regions | One offset per document into records that hold timezone, country and the region names per language. Identical records are stored once |
| Population and boxes | Only documents with a value are stored, as sorted document references followed by the value. A document without a box repeats its point twice |
| Geometry | Original float32 coordinates |
| Prefix lookup | Sorted UTF-8 keys. Every 64th key is complete. Others share an initial byte sequence with the previous key. Two bounds identify a range of document IDs |
| Fuzzy lookup | Trigram directory and delta-coded variable-length IDs. The comparison text is the base name in lower-case ASCII with every other run of bytes replaced by one space. Documents whose legacy text differs keep that text in a sorted override table |
| Reverse lookup | Median document at each interval midpoint, alternating split axes |
| Extra spellings | Keys with a 16-bit length, and two tables of key offset and document sorted by key: ASCII spellings and cleaned keys |
| Comparison lengths | One byte per document. Typo search skips names of the wrong length without reading them |
| Shortlists | For a–z and aa–zz the distinct count and up to 256 leading documents |

The last five sections are derived from the others. Version 2 has only the first
19 sections and stores the static rank instead of the score. `convert` upgrades it.

## Startup and memory

The server maps the file and reads its header. It keeps no table in memory, so
the kernel loads pages when a query needs them. Every `UNLOAD_AFTER` (5 minutes by
default) the server frees all pages that were not read since the last time, so an
unused page stays for at most twice that long. The next query that needs it reads it
from disk again. Set `UNLOAD_AFTER=0` to leave this to the kernel. With the
world file of December 2026 (5,130,144 places) the process uses 18 MiB after
startup, of which 13 MiB are program code and libraries. The previous version
used 431 MiB. The first queries after a cold start wait for the disk.

`verify` reads the whole file, checks all checksums and references and rebuilds
the derived sections. The server does not do this, so run it once after every
download. A damaged record fails the request that reads it. In a complete search
it can stop the server.

Document numbers are internal. They differ from the legacy file and never
appear in a response.

The converter writes a temporary file, syncs it and creates a hard link at
the destination. Choose a filesystem supporting hard links and a fresh output
path. The output is private to the creating user. Mount it read-only for the
server and ensure that the server user can read it.

## Running and testing

Use a binary or container built from this checkout. For Docker, a sample run is

```sh
docker build -t gocoder:local-v3 .
docker run --rm --memory=768m --memory-swap=768m --cpus=4 \
  -e GOMAXPROCS=4 -e DATABASE=/app/database/geocoder.goc \
  -v "$PWD/database:/app/database:ro" -p 127.0.0.1:3000:3000 \
  gocoder:local-v3
```

That budget is an example for serving. File size and workload determine the
actual requirements. The kernel may charge mapped pages to another cgroup
if a different process already populated its page cache. Check both process
RSS and cgroup memory peaks after a cold start.

For limits from 1 to 100 the reader only keeps the leading ranked candidates
and counts all distinct matches. Complete searches, nonpositive limits and
limits above 100 bypass the cache and stream JSON over HTTP. They still sort
all candidate references. Broad exports can require more memory under load.

To compare a legacy file and its converted counterpart, run this outside the
server container with enough memory to open both databases.

```sh
TEST_GPKG="$PWD/database/geocoder.gpkg" TEST_GOC="$PWD/database/geocoder.goc" \
  go test -count=1 -run '^TestWorldParity$' ./geocoder
```

The comparison covers 450 forward queries with different limits, 10,000
reverse queries and 10,000 node lookups. The normal suite creates small
fixtures and does not require either world database.

## Search ranking and benchmarks

Both readers use the same search rules. The static rank includes place type,
capital status and available Wikimedia importance. The reader adds a logarithmic
population score. Changing the score needs a new conversion. New generation also
retains Wikimedia importance that earlier generators discarded.

The file stores a two-byte score per place. For each prefix of one or two
letters it also stores the distinct count and up to 256 leading candidates by
that score. If the language-specific top results could still change, the reader
scans all postings for the prefix.

For a detailed comparison and reproduction steps, see the
[German search quality report](suchqualitaet.md). Both readers supplement
older dictionaries with the same whitespace cleanup and Unicode NFC forms
used by the API. Only changed keys need additional entries. A literal local
name can break a close competition between translated namesakes when at
least two postings are exact and exact postings make up at least half the
matches. The shortlist score bound includes any available local-name bonus.

A sorted index holds additional ASCII spellings of the dictionary. The v3 file
stores it, for v1 files the reader derives it at startup. Each entry points to a place
and a shared spelling. These extra keys support queries from 3 to 128
ASCII characters.
Adjacent swaps are checked for 4–32 characters. For ASCII queries of 3–16
characters, the service also tries one deletion, insertion or replacement
using lowercase letters, space and hyphen. The trigram fallback retains
the original format's single comparison string per place.

To compare builds using the same compact world file, run

```sh
TEST_GOC="$PWD/database/geocoder.goc" go test -count=1 -v ./internal/goc \
  -run '^TestWorld' -bench '^BenchmarkWorldInitials$' -benchmem
```

The ranking diagnostic checks whether the original ID is first for places
with 1 to 40 million recorded inhabitants. It also tests the first four
characters and a single middle transposition of German names with at least
five characters. Shared names and prefixes can have several plausible answers.
The benchmark cycles through a–z with German output and ten results, without
HTTP or the result cache.

## Local load test of version 2 (before search ranking changes)

The test converted a local world file with 4,597,196 places from 2,974,774,491
bytes to 307,376,128 bytes. The server ran in a cgroup v2 limited to 768 MiB
without swap and without a Go memory limit. The clean pages of the database
were advised out of the host cache before startup. Initialization including
validation took 0.43 seconds.

The world parity test passed against the legacy file. Eight local clients
then ran for 120 seconds without the result cache. The mix drew random places: 60% prefix queries, 10% queries with two
swapped letters, 20% reverse lookups and 10% ID lookups. All 962,742 requests
succeeded. The 95th percentile latency was 5.08 ms. The cgroup memory.peak
reached 329 MiB, including the mapped file. A subsequent single request for
`/?q=a&complete=true` returned 238,935 rows and brought that peak to 358 MiB.
No OOM kills occurred.

The same mix with lower limits and a cold cache still answered every request.
Throughput fell from 8,007 requests per second without a limit to 6,168 at
256 MiB, 2,437 at 128 MiB and 382 at 64 MiB.

These figures describe this dataset and request mix. The test did not simulate
concurrent large exports, sustained production traffic or database generation.
Check the deployed file and workload before reducing a production limit.
