# One image serves the API and the website. The data is rebuilt from the official NIA reports at build
# time, so the workbooks and database never need to be committed.

# 1. Build the React site.
FROM node:24-alpine AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# 2. Download the pinned NIA workbooks (hash-checked) and normalize them.
FROM python:3.12-slim AS data
WORKDIR /src
COPY ingestion/requirements.txt ingestion/
RUN pip install --no-cache-dir -r ingestion/requirements.txt
COPY ingestion/ ingestion/
COPY docs/source-manifest.json docs/
RUN python ingestion/fetch.py && python ingestion/normalize.py

# 3. Build the Go binaries and import the facts into SQLite.
FROM golang:1.26 AS api
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/import ./cmd/import
COPY --from=data /src/data/staging/facts.json /tmp/facts.json
RUN mkdir -p /out/data && /out/import --file /tmp/facts.json --db /out/data/bimalens.db

# 4. Small runtime image without a shell, running as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=api /out/server /app/server
COPY --from=api --chown=nonroot:nonroot /out/data /app/data
COPY --from=web /src/frontend/dist /app/public
ENV BIMALENS_DB=/app/data/bimalens.db STATIC_DIR=/app/public PORT=8080
EXPOSE 8080
ENTRYPOINT ["/app/server"]
