include .env

.PHONY: up down logs build load serve curl kbn clean

up:
	docker compose up -d

logs:
	docker compose logs -f --tail=100

down:
	docker compose down -v

clean:
	rm -rf bin

build:
	go mod tidy
	mkdir -p bin
	go build -o bin/loader ./cmd/loader
	go build -o bin/server ./cmd/server
	chmod +x bin/loader bin/server

load: build
	ES_URL=$(ES_URL) INDEX=$(INDEX) PG_DSN=$(PG_DSN) ./bin/loader

serve: build
	ES_URL=$(ES_URL) INDEX=$(INDEX) SERVER_PORT=$(SERVER_PORT) ./bin/server

curl:
	curl -s -XPOST "$(ES_URL)/$(INDEX)/_graph/explore" -H 'Content-Type: application/json' -d '{
	  "vertices":[{"field":"src"},{"field":"dst"}],
	  "connections":{"vertices":[{"field":"src"},{"field":"dst"}]},
	  "controls":{"use_significance":false,"sample_size":2000},
	  "guiding_query":{"bool":{"should":[{"term":{"src":"table:orders"}},{"term":{"dst":"table:orders"}}]}}
	}' | jq '.vertices | length'

kbn:
	@echo "Open Kibana: http://localhost:5601 — create a Graph workspace on index '$(INDEX)' with fields src,dst"
