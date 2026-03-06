FROM golang:1.24-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o /out/dcn-coordinator ./cmd/dcn-coordinator

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=builder /out/dcn-coordinator /app/dcn-coordinator

ENV PORT=6060
ENV SQLITE_PATH=/data/coordinator.db
ENV HEARTBEAT_SECONDS=10

EXPOSE 6060
VOLUME ["/data"]

ENTRYPOINT ["/app/dcn-coordinator"]
