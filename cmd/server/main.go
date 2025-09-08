package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Response structures for parsing Elasticsearch graph response
type GraphResponse struct {
	Took        int          `json:"took"`
	TimedOut    bool         `json:"timed_out"`
	Failures    []any        `json:"failures"`
	Vertices    []Vertex     `json:"vertices"`
	Connections []Connection `json:"connections"`
}

type Vertex struct {
	Field  string  `json:"field"`
	Term   string  `json:"term"`
	Weight float64 `json:"weight"`
	Depth  int     `json:"depth"`
}

type Connection struct {
	Source   int     `json:"source"`
	Target   int     `json:"target"`
	Weight   float64 `json:"weight"`
	DocCount int     `json:"doc_count"`
}

type ReadableResponse struct {
	Lineage []string `json:"lineage"`
	Summary string   `json:"summary"`
}

func env(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func convertToReadable(graphResp *GraphResponse) *ReadableResponse {
	if len(graphResp.Vertices) == 0 {
		return &ReadableResponse{
			Lineage: []string{},
			Summary: "No lineage found",
		}
	}

	// Build lineage relationships from connections
	var lineageLines []string

	// Create a map of vertex index to vertex term for quick lookup
	vertexMap := make(map[int]string)
	for i, vertex := range graphResp.Vertices {
		vertexMap[i] = vertex.Term
	}

	// Process each connection to build readable lineage
	processed := make(map[string]bool)
	for _, conn := range graphResp.Connections {
		sourceVertex := vertexMap[conn.Source]
		targetVertex := vertexMap[conn.Target]

		// Skip self-loops for cleaner output
		if sourceVertex == targetVertex {
			continue
		}

		// Create a readable lineage entry
		lineageEntry := fmt.Sprintf("%s -> %s (weight: %.3f, docs: %d)",
			sourceVertex, targetVertex, conn.Weight, conn.DocCount)

		// Avoid duplicates
		if !processed[lineageEntry] {
			lineageLines = append(lineageLines, lineageEntry)
			processed[lineageEntry] = true
		}
	}

	// Create summary
	var summary strings.Builder
	if len(lineageLines) == 0 {
		summary.WriteString("No direct lineage connections found")
	} else {
		summary.WriteString(fmt.Sprintf("Found %d lineage connections", len(lineageLines)))
	}

	return &ReadableResponse{
		Lineage: lineageLines,
		Summary: summary.String(),
	}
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

		// Check if readable format is requested
		readable, _ := strconv.ParseBool(r.URL.Query().Get("readable"))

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

		// Read the response body
		responseBody, err := io.ReadAll(res.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.WriteHeader(res.StatusCode)

		// If readable format is not requested, return raw response
		if !readable {
			w.Write(responseBody)
			return
		}

		// Parse the graph response and convert to readable format
		var graphResp GraphResponse
		if err := json.Unmarshal(responseBody, &graphResp); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"failed to parse graph response: %v"}`, err), http.StatusInternalServerError)
			return
		}

		readableResp := convertToReadable(&graphResp)
		if err := json.NewEncoder(w).Encode(readableResp); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	})

	log.Printf("server listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
