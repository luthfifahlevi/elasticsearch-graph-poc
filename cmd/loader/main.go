package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	logpkg "log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq" // PostgreSQL driver
)

type EdgeDoc struct {
	Src   string    `json:"src"`
	Dst   string    `json:"dst"`
	Etype string    `json:"etype"`
	Svc   string    `json:"svc,omitempty"`
	Ts    time.Time `json:"ts"`
}

func mustEnv(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func ensureIndex(es *elasticsearch.Client, index string) error {
	mapping := `{
	  "mappings": {"properties": {
	    "src": {"type":"keyword"},
	    "dst": {"type":"keyword"},
	    "etype": {"type":"keyword"},
	    "svc": {"type":"keyword"},
	    "ts": {"type":"date"}
	  }}
	}`
	res, err := es.Indices.Create(index, es.Indices.Create.WithBody(strings.NewReader(mapping)))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	// 400 if exists; ignore
	return nil
}

func main() {
	_ = godotenv.Load()
	esURL := mustEnv("ES_URL", "http://localhost:9200")
	pgDSN := mustEnv("PG_DSN", "postgres://compass:compass@localhost:5432/compass?sslmode=disable")
	index := mustEnv("INDEX", "lineage_edges")

	// ES client
	es, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{esURL}})
	if err != nil {
		logpkg.Fatalf("es client: %v", err)
	}
	if err := ensureIndex(es, index); err != nil {
		logpkg.Printf("ensure index: %v", err)
	}

	// PG
	db, err := sql.Open("postgres", pgDSN)
	if err != nil {
		logpkg.Fatalf("pg open: %v", err)
	}
	defer db.Close()

	rows, err := db.Query(`SELECT src_urn, dst_urn, edge_type FROM lineage_graph`)
	if err != nil {
		logpkg.Fatalf("pg query: %v", err)
	}
	defer rows.Close()

	var bulk bytes.Buffer
	enc := json.NewEncoder(&bulk)
	count := 0
	for rows.Next() {
		var src, dst, et string
		if err := rows.Scan(&src, &dst, &et); err != nil {
			logpkg.Fatal(err)
		}
		doc := EdgeDoc{Src: src, Dst: dst, Etype: et, Ts: time.Now()}
		meta := map[string]any{"index": map[string]any{"_index": index}}
		if err := enc.Encode(meta); err != nil {
			logpkg.Fatal(err)
		}
		if err := enc.Encode(&doc); err != nil {
			logpkg.Fatal(err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		logpkg.Fatal(err)
	}

	if count == 0 {
		logpkg.Println("no edges to index")
		return
	}

	resp, err := es.Bulk(bytes.NewReader(bulk.Bytes()))
	if err != nil {
		logpkg.Fatalf("bulk index: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b := new(bytes.Buffer)
		b.ReadFrom(resp.Body)
		logpkg.Fatalf("bulk status %d: %s", resp.StatusCode, b.String())
	}
	logpkg.Printf("indexed %d edges into %s", count, index)

	// quick refresh
	hreq, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, fmt.Sprintf("%s/%s/_refresh", esURL, index), nil)
	if hresp, err := http.DefaultClient.Do(hreq); err == nil {
		hresp.Body.Close()
	}
}
