# Compass Lineage + Elastic Graph PoC

This PoC spins up **Elasticsearch + Kibana + Postgres**, loads lineage edges from Postgres into an **edge-as-document** index, and exposes a tiny backend endpoint that wraps **Elastic Graph Explore API** for neighbor exploration. No semantic search, no embeddings.

## Quickstart

### 1) Bring up the stack
```bash
cp .env.example .env
make up && make logs
# Wait until ES, Kibana, and Postgres are healthy
```

### 2) Build and load edges
```bash
make build
make load   # reads PG lineage_graph → indexes into ES index $INDEX
```

### 3) Explore via BE shim
```bash
make serve &
# Then:
curl "http://localhost:8089/graph/expand?urn=table:orders&readable=true" | jq # readable can be omitted
```

### 4) Explore in Kibana Graph UI
- Open **http://localhost:5601**
- Create a **Graph** workspace for index **`lineage_edges`**
- Add **Vertices**: fields `src` and `dst`
- Open `Settings` in right header kibana: set **Significant links** to `false` and **Certainty** to be `1`
- Seed `table:orders` in the search bar → **Expand** to see neighbors

### 5) Notes
- This PoC models lineage edges as co-occurring terms so Graph can reveal neighbors/hubs fast. Use **Postgres** (or a future Graph DB) for multi-hop path queries and exact traversal.
- Security is disabled for simplicity. For real env, enable TLS/auth and use API keys.
- If your ES client lacks Graph helper methods, call `/_graph/explore` with a raw HTTP request as shown in the server note.
```

