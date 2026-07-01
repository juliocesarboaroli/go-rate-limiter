FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod ./
COPY . .
RUN go mod download && CGO_ENABLED=0 GOOS=linux go build -o /rate-limiter ./cmd/server

FROM golang:1.25-alpine AS test
WORKDIR /app
COPY go.mod ./
COPY . .
RUN go mod tidy
CMD ["go", "test", "./...", "-v"]

FROM alpine:3.19 AS final
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=builder /rate-limiter .
EXPOSE 8080
ENTRYPOINT ["/app/rate-limiter"]
