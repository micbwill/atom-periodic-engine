FROM golang:1.23-bookworm
WORKDIR /app
COPY . .
RUN CGO_ENABLED=1 go build -ldflags="-s -w" -o /usr/local/bin/atom-slacheck ./cmd/slacheck && \
    CGO_ENABLED=1 go build -ldflags="-s -w" -o /usr/local/bin/atom-ledger ./cmd/clusterledger && \
    CGO_ENABLED=1 go build -ldflags="-s -w" -o /usr/local/bin/atom-saas ./cmd/saas
CMD ["sh", "-c", "atom-slacheck && atom-ledger"]
