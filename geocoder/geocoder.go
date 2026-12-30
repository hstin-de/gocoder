package geocoder

import (
	"encoding/binary"
	"fmt"
	"io"
	"iter"
	"log"
	"os"
	"runtime"
	"slices"
	"sort"

	"hstin/gocoder/config"
	"hstin/gocoder/internal/goc"
	"hstin/gocoder/internal/search"
	"hstin/gocoder/structures"
	"hstin/gocoder/utils"
)

type Geocoder struct {
	DocumentMap structures.DocumentMap
	cache       resultCache
	folded      search.Folded
	compact     *goc.DB
	nSearch     *NodesSearch
	Trie        *structures.Trie
	Index       *structures.Index
	KDTree      *structures.KDTree
}

func (g *Geocoder) Close() error {
	if g.compact != nil {
		return g.compact.Close()
	}
	return g.nSearch.Close()
}

// Unload frees database pages that nobody has read since the previous call.
// Version 1 files stay in memory.
func (g *Geocoder) Unload() error {
	if g.compact == nil {
		return nil
	}
	return g.compact.Unload()
}

func NewGeocoder(DatabaseFile string) (*Geocoder, error) {
	log.Println("Initializing Geocoder...")
	log.Println("Loading Database...")

	f, err := os.Open(DatabaseFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var signature [8]byte
	if _, err := f.ReadAt(signature[:], 0); err != nil {
		return nil, err
	}
	if string(signature[:]) == goc.Magic {
		db, err := goc.Open(f)
		if err != nil {
			return nil, err
		}
		return &Geocoder{compact: db}, nil
	}
	if string(signature[:]) == goc.MagicV2 {
		return nil, fmt.Errorf("%s is a version 2 database, upgrade it once with: gocoder convert OLD.goc NEW.goc", DatabaseFile)
	}
	if string(signature[:5]) == "GOCDB" {
		return nil, fmt.Errorf("unsupported GOC database version %q", signature)
	}
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}

	// Read header to get offsets and sizes (10 uint64 values)
	header := make([]byte, 8*10) // 10 uint64 values
	if _, err := io.ReadFull(f, header); err != nil {
		return nil, err
	}

	nodesOffset := binary.LittleEndian.Uint64(header[0:])
	nodesSize := binary.LittleEndian.Uint64(header[8:])
	stringsOffset := binary.LittleEndian.Uint64(header[16:])
	stringsSize := binary.LittleEndian.Uint64(header[24:])
	dmOffset := binary.LittleEndian.Uint64(header[32:])
	dmSize := binary.LittleEndian.Uint64(header[40:])
	trieOffset := binary.LittleEndian.Uint64(header[48:])
	trieSize := binary.LittleEndian.Uint64(header[56:])
	indexOffset := binary.LittleEndian.Uint64(header[64:])
	indexSize := binary.LittleEndian.Uint64(header[72:])

	// Read KDTree size
	var kdTreeSize uint64
	if err := binary.Read(f, binary.LittleEndian, &kdTreeSize); err != nil {
		return nil, err
	}

	// Reject truncated or unknown files before allocating legacy indexes.
	size := uint64(st.Size())
	if nodesOffset < 96 || nodesOffset > size || nodesSize == 0 || nodesSize%structures.NodeSize != 0 {
		return nil, fmt.Errorf("invalid legacy database header")
	}
	for i := 0; i < 64; i += 16 {
		off, length, next := binary.LittleEndian.Uint64(header[i:]), binary.LittleEndian.Uint64(header[i+8:]), binary.LittleEndian.Uint64(header[i+16:])
		if length > size-off || off+length != next {
			return nil, fmt.Errorf("invalid legacy section bounds")
		}
	}
	if indexSize > size-indexOffset || kdTreeSize != size-indexOffset-indexSize {
		return nil, fmt.Errorf("invalid legacy database size")
	}
	kdTreeOffset := indexOffset + indexSize

	// Languages start right after the header + kdTreeSize field
	languagesOffset := uint64(8*10 + 8)

	// Read languages section
	if _, err := f.Seek(int64(languagesOffset), io.SeekStart); err != nil {
		return nil, err
	}

	var languageCount uint64
	if err := binary.Read(f, binary.LittleEndian, &languageCount); err != nil {
		return nil, err
	}

	if languageCount > (nodesOffset-96)/8 {
		return nil, fmt.Errorf("invalid language count")
	}
	remaining := nodesOffset - 96 - languageCount*8
	languages := make([]string, 0, languageCount)
	for i := uint64(0); i < languageCount; i++ {
		var langLength uint64
		if err := binary.Read(f, binary.LittleEndian, &langLength); err != nil {
			return nil, err
		}
		if langLength > remaining {
			return nil, fmt.Errorf("invalid language length")
		}
		remaining -= langLength
		langData := make([]byte, langLength)
		if _, err := io.ReadFull(f, langData); err != nil {
			return nil, err
		}
		languages = append(languages, string(langData))
	}

	languageMap := make(map[string]int, len(languages))
	for i, lang := range languages {
		languageMap[lang] = i + 1
	}

	var (
		nSearch     NodesSearch
		documentMap structures.DocumentMap
		trie        structures.Trie
		index       structures.Index
		KDTree      structures.KDTree
	)

	// The node endpoint also needs this index in reverse-only mode.
	log.Printf("Loading document map (%d MB)...", dmSize/1024/1024)
	if err := documentMap.LoadFromFile(f, int64(dmOffset), dmSize); err != nil {
		return nil, err
	}
	runtime.GC()
	var folded search.Folded
	if config.EnableForward {
		// 2. Load Trie
		log.Printf("Loading trie (%d MB)...", trieSize/1024/1024)
		if err := trie.LoadFromFile(f, int64(trieOffset), trieSize); err != nil {
			return nil, err
		}
		var words search.FoldedBuilder
		trie.Walk(func(key string, ids []int64) {
			words.Add(key, search.Matches{Count: len(ids), ID: func(i int) int { return int(ids[i]) }})
		})
		folded = words.Build()
		runtime.GC()

		// 3. Load Index
		log.Printf("Loading index (%d MB)...", indexSize/1024/1024)
		if err := index.LoadFromFile(f, int64(indexOffset), indexSize); err != nil {
			return nil, err
		}
		runtime.GC()

	}

	if config.EnableReverse {

		// 4. Load KDTree
		log.Printf("Loading KD tree (%d MB)...", kdTreeSize/1024/1024)
		if err := KDTree.LoadFromFile(f, int64(kdTreeOffset), kdTreeSize); err != nil {
			return nil, err
		}
		runtime.GC()

	}

	// Use the same inode for metadata and indexes even across an atomic replacement.
	if err := nSearch.LoadSingleFile(f, int64(nodesOffset), nodesSize, int64(stringsOffset), stringsSize, languageMap); err != nil {
		return nil, err
	}

	// Final garbage collection
	runtime.GC()
	log.Printf("Geocoder initialization complete")

	return &Geocoder{
		DocumentMap: documentMap,
		folded:      folded,
		nSearch:     &nSearch,
		Trie:        &trie,
		Index:       &index,
		KDTree:      &KDTree,
	}, nil
}

func (g *Geocoder) Search(query string, maxResults int, useCache bool, lang string) (map[string]interface{}, bool) {
	q := search.Normalize(query)
	if q == "" || !config.EnableForward {
		return map[string]interface{}{"found": 0, "results": []Node{}}, false
	}
	key := cacheKey{q, lang, maxResults}
	cacheable := useCache && !config.DisableCache && maxResults > 0 && maxResults <= 100 && len(q) <= 512 && len(lang) <= 32
	if cacheable {
		if entry, ok := g.cache.get(key); ok {
			nodes := make([]Node, len(entry.hits))
			for i, hit := range entry.hits {
				if g.compact != nil {
					nodes[i] = g.compact.Node(int(hit.doc), lang)
				} else {
					nodes[i] = g.nSearch.GetNode(hit.doc, lang)
				}
				nodes[i].Rank = hit.rank
			}
			return map[string]interface{}{"found": entry.found, "results": nodes}, true
		}
	}
	found, seq := g.searchUncached(q, lang, maxResults)
	size := found
	if maxResults > 0 {
		size = min(maxResults, size)
	}
	nodes := make([]Node, 0, size)
	for node := range seq {
		nodes = append(nodes, node)
	}
	if cacheable {
		g.cache.put(key, nodes, found)
	}
	return map[string]interface{}{"found": found, "results": nodes}, false
}

// StreamSearch bypasses the cache. Consume the iterator before closing the database.
func (g *Geocoder) StreamSearch(query, lang string, limit int) (int, iter.Seq[Node]) {
	q := search.Normalize(query)
	if q == "" || !config.EnableForward {
		return 0, slices.Values([]Node{})
	}
	return g.searchUncached(q, lang, limit)
}

func (g *Geocoder) searchUncached(q, lang string, limit int) (int, iter.Seq[Node]) {
	if g.compact != nil {
		return g.compact.Search(q, lang, limit)
	}
	nodes, found := g.searchLegacy(q, lang, limit)
	return found, slices.Values(nodes)
}

func (g *Geocoder) searchLegacy(normalizedQuery, lang string, maxResults int) ([]Node, int) {
	returnMap := make(map[int64]Node)
	lookup := func(key string) search.Matches {
		ids, n := g.Trie.Matches(key)
		return search.Matches{Count: len(ids), Exact: n, ID: func(i int) int { return int(ids[i]) }}
	}
	add := func(i int, match search.Match) int {
		raw := g.nSearch.Nodes[i]
		if _, ok := returnMap[raw.ID]; !ok {
			node, names := g.nSearch.nodeWithNames(int64(i), lang)
			node.Rank = search.Base(node.Rank, node.Population) + match.Bonus([]byte(node.Name), []byte(names[0]), func(yield func([]byte) bool) {
				for _, name := range names[1:] {
					if !yield([]byte(name)) {
						return
					}
				}
			})
			returnMap[node.ID] = node
		}
		return len(returnMap)
	}
	fuzzy := func(q string, d int, emit func(int, int)) {
		g.Index.VisitMatches(q, d, func(id int64, edits int) { emit(int(id), edits) })
	}
	g.folded.Visit(normalizedQuery, search.Source{Prefix: lookup, Exact: g.Trie.Exact, Fuzzy: fuzzy}, nil, add)

	// Collect and sort the nodes
	returnDocs := sortNodes(utils.MapToSlice(returnMap))
	foundElements := len(returnDocs)

	if maxResults > 0 && len(returnDocs) > maxResults {
		returnDocs = returnDocs[:maxResults]
	}
	return returnDocs, foundElements
}

func (g *Geocoder) Reverse(lat float64, lng float64, lang string) map[string]interface{} {
	if !config.EnableReverse {
		return map[string]interface{}{"results": []Node{}}
	}
	if g.compact != nil {
		return map[string]interface{}{"results": []Node{g.compact.Reverse([2]float32{float32(lat), float32(lng)}, lang)}}
	}
	results := g.KDTree.KNN(
		structures.NewPoint(0, [2]float32{float32(lat), float32(lng)}),
		1,
	)
	if len(results) == 0 {
		return map[string]interface{}{
			"results": []Node{},
		}
	}

	return map[string]interface{}{
		"results": []Node{g.nSearch.GetNode(results[0].ID, lang)},
	}
}

func (g *Geocoder) GetNode(docID int64, lang string) Node {
	node, _ := g.LookupNode(docID, lang)
	return node
}

func (g *Geocoder) LookupNode(id int64, lang string) (Node, bool) {
	if g.compact != nil {
		return g.compact.Lookup(id, lang)
	}
	doc, ok := g.DocumentMap[id]
	if !ok {
		return Node{}, false
	}
	return g.nSearch.GetNode(int64(doc), lang), true
}

func sortNodes(nodes []Node) []Node {
	// Sort by Rank descending
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Rank != nodes[j].Rank {
			// Primary sort: higher rank first
			return nodes[i].Rank > nodes[j].Rank
		}
		if nodes[i].Name != nodes[j].Name {
			// Secondary sort: if ranks are equal, sort by name alphabetically
			return nodes[i].Name < nodes[j].Name
		}
		// Tertiary sort: if rank and name are the same, sort by ID
		return nodes[i].ID < nodes[j].ID
	})

	return nodes
}
