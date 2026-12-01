# Compila los comandos migrate y seed de auth (auth/cmd) para crear las
# tablas y los roles en el Postgres e2e. La imagen final lleva solo los dos
# binarios: no copia ningún .env.
FROM golang:1.26-alpine AS builder
WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o migrate ./cmd/migrate && \
    CGO_ENABLED=0 go build -ldflags="-s -w" -o seed ./cmd/seed

FROM alpine:3.21
RUN adduser -S appuser
WORKDIR /app
COPY --from=builder /app/migrate /app/seed ./
USER appuser
CMD ["sh", "-c", "./migrate && ./seed"]
