FROM golang:1.26-alpine AS builder

ARG GOOSE_VERSION=v3.28.0

WORKDIR /src

ENV CGO_ENABLED=0

RUN go install -trimpath -ldflags="-s -w" \
    -tags="no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb" \
    github.com/pressly/goose/v3/cmd/goose@${GOOSE_VERSION}

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
    && go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
    && cp /go/bin/goose /out/goose

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app

COPY --from=builder /out/ /app/
COPY migrations /app/migrations

USER 65532:65532

EXPOSE 8080

ENTRYPOINT ["/app/api"]
