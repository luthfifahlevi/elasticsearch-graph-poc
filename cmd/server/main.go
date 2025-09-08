package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/joho/godotenv"
)

func env(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func main() {
	_ = godotenv.Load()
	esURL := env("ES_URL", "http://localhost:9200")
	index := env("INDEX", "lineage_edges")
	port := env("SERVER_PORT", "8089")

	http.HandleFunc("/graph/expand", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		urn := r.URL.Query().Get("urn")
		if urn == "" {
			http.Error(w, `{"error":"missing urn"}`, http.StatusBadRequest)
			return
		}

		body := map[string]any{
			// Seed docs: match edges where src==urn or dst==urn
			"query": map[string]any{
				"bool": map[string]any{
					"should": []any{
						map[string]any{"term": map[string]any{"src": urn}},
						map[string]any{"term": map[string]any{"dst": urn}},
					},
				},
			},
			// Seed terms: start spidering from the same URN on both fields
			"vertices": []map[string]any{
				{"field": "src", "include": []map[string]any{{"term": urn}}},
				{"field": "dst", "include": []map[string]any{{"term": urn}}},
			},
			// Ask for connections between src and dst terms
			"connections": map[string]any{
				"vertices": []map[string]any{
					{"field": "src", "size": 5, "min_doc_count": 1},
					{"field": "dst", "size": 5, "min_doc_count": 1},
				},
			},
			// Turn off statistical significance (we want explicit edges)
			"controls": map[string]any{
				"use_significance": false,
				"sample_size":      5000,
			},
		}

		var buf bytes.Buffer
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		url := fmt.Sprintf("%s/%s/_graph/explore", esURL, index)
		res, err := http.Post(url, "application/json", &buf)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		w.WriteHeader(res.StatusCode)
		io.Copy(w, res.Body)
	})

	log.Printf("server listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
