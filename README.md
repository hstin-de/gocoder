# Gocoder

Gocoder is a fast, scalable geocoding service written in Go, capable of converting place names to coordinates (forward geocoding) and coordinates to place names (reverse geocoding). It processes data from OpenStreetMap, Who's On First administrative boundaries, and Wikimedia importance scores, creating a highly optimized geographic database.

## Database formats

The same server supports Gocoder v1 and v3. It detects the format from the
file header, regardless of the filename. Existing v1 deployments can keep
their database and configuration.

| Format | Generator output | Server input |
| --- | --- | --- |
| v1 (default) | `OUTPUT=geocoder.gpkg` | `DATABASE=geocoder.gpkg` |
| v3 (compact) | `OUTPUT=geocoder.goc` | `DATABASE=geocoder.goc` |

Gocoder's v1 `.gpkg` is a custom binary format distinct from GIS GeoPackage.
Only an output path ending in `.goc` selects v3 during generation.

### Conversion from v1 or v2 to v3

The server no longer reads v2 files. Convert them once, for example with
`./gocoder convert old.goc new.goc`. It takes a few seconds.

To migrate a local database, run these commands from the project directory.

```bash
go build -o gocoder .
./gocoder convert database/geocoder.gpkg database/geocoder.goc
./gocoder verify database/geocoder.goc
DATABASE=./database/geocoder.goc ./gocoder server
```

With a converted file in `./database`, Compose can build and start this checkout.

```bash
GOCODER_DB=geocoder.goc docker compose up --build gocoder
```

The converter leaves the input in place and refuses to replace an existing
output. Choose a new filename for each refresh. The server only checks
the header when it starts. Run `verify` once after a download, it checks every
checksum and reference. Never truncate
or modify a mapped file in place. Switch `DATABASE` to a new file and restart.
To roll back, point it at the original file.

The compact reader maps column data and the search indexes directly from disk.
It uses a sorted prefix dictionary, compressed trigram lists and a balanced
KD-tree stored as document IDs. Repeated regions share one representation.
Localized names store only differences from the default. See the
[format and deployment notes](docs/compact.md) for limits and testing.

## Installation

### Prerequisites

* Go 1.23.3 or newer
* Docker (optional)
* osmium-tool
* Sufficient storage (varies by geographic coverage)

### Building from Source

```bash
git clone https://github.com/hstin-de/gocoder
cd gocoder
go mod download
CGO_ENABLED=0 go build -a -installsuffix cgo -ldflags '-w -s' -o gocoder .
```

### Docker Setup

Docker images are published on [GitHub Container Registry (GHCR)](https://ghcr.io/hstin-de/gocoder).

```bash
docker pull ghcr.io/hstin-de/gocoder:latest
```

## Usage

### Step 1: Generate Database

Set `OUTPUT` to a new `.goc` path to generate a compact database with this build. The generator needs space for a temporary legacy file in the same directory. To convert an existing database, skip generation and use the migration commands above.

#### Download Required Data

Download the required data manually:

* **OpenStreetMap Data** (example Germany): [Geofabrik](https://download.geofabrik.de/europe/germany-latest.osm.pbf)
* **Who's On First Database**: [geocode.earth](https://data.geocode.earth/wof/dist/sqlite/whosonfirst-data-admin-latest.db.bz2) (unzip first)
* **Wikimedia Importance Scores**: [Nominatim](https://nominatim.org/data/wikimedia-importance.csv.gz)

or use the provided download script to automatically fetch and extract all required datasets:

```bash
# Make script executable and run
chmod +x download-data.sh
./download-data.sh
```

#### Generate Database

Run database generation using Docker:

```bash
docker run --rm \
  -v $(pwd)/data:/data \
  -v $(pwd)/database:/app/database \
  -e PLANET=/data/germany-latest.osm.pbf \
  -e WHOS_ON_FIRST=/data/whosonfirst-data-admin-latest.db \
  -e WIKIMEDIA_IMPORTANCE=/data/wikimedia-importance.csv.gz \
  -e OUTPUT=/app/database/germany.gpkg \
  ghcr.io/hstin-de/gocoder:latest ./gocoder generate
```

For configuration parameters, refer to the [Configuration](CONFIGURATION.md) file.

Generation includes:

1. Administrative boundary extraction.
2. Who's On First area processing.
3. OpenStreetMap node enrichment. Missing population and Wikidata tags are filled in from the municipal boundary with the same name.
4. Index building (Trie, KD-Tree).
5. Binary database serialization.

### Step 2: Start Server

**Docker Compose:**

```yaml
version: '3.8'

services:
  gocoder:
    image: ghcr.io/hstin-de/gocoder:latest
    ports:
      - "3000:3000"
    volumes:
      - ./database:/app/database
    environment:
      - DATABASE=/app/database/germany.gpkg
      - ENABLE_FORWARD=true
      - ENABLE_REVERSE=true
    command: ["./gocoder", "server"]
    restart: unless-stopped
```

**Docker Run:**

```bash
docker run -d \
  -p 3000:3000 \
  -v $(pwd)/database:/app/database \
  -e DATABASE=/app/database/germany.gpkg \
  -e ENABLE_FORWARD=true \
  -e ENABLE_REVERSE=true \
  ghcr.io/hstin-de/gocoder:latest
```

## API Reference

### Forward Geocoding

The [German search quality report](docs/suchqualitaet.md) explains how
ranking works, compares two builds on the same world file, and lists
remaining ambiguous searches and reproducible test commands.

Both database formats rank complete names, word matches and prefixes using
the requested language, local name, place importance and population. Search
also checks common spelling variants such as `München`, `Munchen` and
`Muenchen`. Plain Latin input can also match accented spellings such as
`São Paulo`. Explicit accents narrow autocomplete, so `Köl` matches `Köln`
without pulling in every place starting with `Kol`.

With fewer than ten distinct prefix hits and no exact match, the service
checks adjacent swaps and common single-character typos against indexed
names and aliases before trying the trigram fallback. New database builds
include semicolon-separated OSM alternative and short names. Existing
databases continue to use the aliases they already contain.
`found` counts distinct matching places before applying the result limit.


* **Endpoint**: `GET /`

**Parameters:**

* `q`: Search query (required).
* `max`: Max results (default: 10).
* `complete`: Return all results (default: false).
* `cache`: Enable caching (default: true). Set to false to bypass reads and writes. The `X-Geocache` response header reports `HIT` or `MISS`.
* `lang`: Language preference.

**Example:**

```bash
curl "http://localhost:3000/?q=Berlin&max=5&lang=en"
```

### Reverse Geocoding

* **Endpoint**: `GET /reverse`

**Parameters:**

* `lat`: Latitude (required).
* `lng`: Longitude (required).
* `lang`: Language preference.

**Example:**

```bash
curl "http://localhost:3000/reverse?lat=52.517&lng=13.389&lang=en"
```

### Node Lookup

* **Endpoint**: `GET /node/:id`

**Example:**

```bash
curl "http://localhost:3000/node/240109189?lang=en"
```

Unknown node IDs return HTTP 404. Invalid IDs and invalid coordinates return HTTP 400.

## Tests

```bash
go test ./...
go test -race ./...
go vet ./...
```

## Licensing

The source code is released under the [MIT License](LICENSE). This does not cover the data.

A generated database is a derivative of OpenStreetMap. Publish it only under the [Open Database License 1.0](https://opendatacommons.org/licenses/odbl/1-0/) and keep the [notices](NOTICE) with it. Applications that use Gocoder must credit [OpenStreetMap contributors](https://www.openstreetmap.org/copyright). Region names come from [Who's On First](https://whosonfirst.org/docs/licenses/), which includes sources that require attribution.
