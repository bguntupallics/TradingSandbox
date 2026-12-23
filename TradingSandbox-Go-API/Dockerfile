FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/server .

FROM alpine:3.25

RUN apk add --no-cache ca-certificates curl tzdata

COPY --from=builder /app/server /server

EXPOSE 8080

ENTRYPOINT ["/server"]
