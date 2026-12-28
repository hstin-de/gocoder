# Compact database format (v2)

GOCDB002 targets 64-bit Linux. The input is a complete Gocoder v1 database
with a forward index, dense internal document IDs and a balanced KD-tree.
Use the same country and timezone tables when building and serving it.
Conversion preserves existing ranking, alias normalization, coordinate precision
and distance calculations. A conversion cannot recover names missing from the
original index.

## Layout

The first 4096 bytes hold the eight-byte signature, a 32-bit place count, a
32-bit section count, 18 directory entries and a CRC32 over the first 4092
bytes. Each entry holds an absolute 64-bit offset, a 32-bit length and a CRC32
of the section contents. The fields use little-endian encoding and the IEEE CRC
polynomial. Sections start at multiples of 4096 bytes and must each be smaller
than 4 GiB. CRCs detect accidental corruption. Use files from a trusted source.

| Data | Encoding |
| --- | --- |
| Languages | Default name plus up to 15 additional languages |
| IDs and rank | 64-bit OSM IDs, sorted 32-bit document references and 16-bit ranks in separate columns |
| Names | One offset per document, a language mask, base name and differing translations |
| Details | Shared region offset, population, timezone, country, optional box offset |
| Geometry | Original float32 coordinates and boxes. A zero box offset repeats the point twice |
| Prefix lookup | Sorted UTF-8 keys. Every 64th key is complete. Others share an initial byte sequence with the previous key. Two bounds identify a range of document IDs |
| Fuzzy lookup | Trigram directory, delta-coded variable-length IDs, offsets and normalized comparison text |
| Reverse lookup | Median document at each interval midpoint, alternating split axes |

The converter writes a temporary file, syncs it and creates a hard link at
the destination. Choose a filesystem supporting hard links and a fresh output
path. The output is private to the creating user. Mount it read-only for the
server and ensure that the server user can read it.

## Running and testing

Use a binary or container built from this checkout. For Docker, a sample run is

```sh
docker build -t gocoder:local-v2 .
docker run --rm --memory=768m --memory-swap=768m --cpus=4 \
  -e GOMAXPROCS=4 -e DATABASE=/app/database/geocoder.goc \
  -v "$PWD/database:/app/database:ro" -p 127.0.0.1:3000:3000 \
  gocoder:local-v2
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

## Local load test

The test converted a local world file with 4,597,196 places from 2,974,774,491
bytes to 465,047,552 bytes. The Linux container ran with the limits shown
above, without a Go memory limit. A fresh copy of the database was synced
and its clean pages were advised out of the host cache before startup.
Initialization including validation took 0.97 seconds.

After checking 200 query and language combinations against legacy responses,
16 local clients ran for 120 seconds. The mix repeated those combinations,
bypassed the cache for roughly half of those requests, and included reverse,
ID, short-page and full Berlin queries. About 5% of requests used random
numeric strings. All 1,808,859 requests succeeded. The 95th percentile latency
was 3.60 ms. The container's cgroup v2 memory.peak reached 472 MiB, including
the mapped file. A subsequent single request for `/?q=a&complete=true` returned
238,935 rows and brought that peak to 500 MiB. No OOM kills or restarts occurred.

These figures describe this dataset and request mix. The test did not simulate
concurrent large exports, sustained production traffic or database generation.
Check the deployed file and workload before reducing a production limit.
