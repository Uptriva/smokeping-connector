FROM golang:1.27-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /smokeping-connector ./cmd/connector

FROM alpine:3.21

RUN adduser -D -u 1000 connector
USER connector

COPY --from=builder /smokeping-connector /usr/local/bin/smokeping-connector

EXPOSE 8086 9100

ENTRYPOINT ["smokeping-connector"]
CMD ["-config", "/etc/smokeping-connector/config.yaml"]
