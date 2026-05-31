# Stage 1: build
FROM golang:1.22-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /tfep-gateway ./cmd/tfep-gateway

# Stage 2: minimal runtime image
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /tfep-gateway /tfep-gateway

EXPOSE 2525 25

VOLUME ["/data"]
WORKDIR /data

ENTRYPOINT ["/tfep-gateway"]
CMD ["serve", "--config", "/data/config.yaml"]
