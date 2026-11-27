.PHONY: setup fetch watch import test dev-api dev-ui build
setup:
	python -m pip install -r ingestion/requirements.txt
	cd backend && go mod download
	cd frontend && npm ci
fetch:
	python ingestion/fetch.py
watch:
	python ingestion/watch.py
import:
	python ingestion/normalize.py
	cd backend && go run ./cmd/import --file ../data/staging/facts.json
test:
	python -m unittest discover -s ingestion/tests -v
	cd backend && go test ./...
	cd frontend && npm test
build:
	cd backend && go build ./cmd/server ./cmd/import
	cd frontend && npm run build
dev-api:
	cd backend && go run ./cmd/server
dev-ui:
	cd frontend && npm run dev
