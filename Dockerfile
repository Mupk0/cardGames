# ---------- BUILD STAGE ----------
FROM golang:1.22-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Собираем Go-сервер
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o server ./cmd/server

# ---------- RUNTIME STAGE ----------
FROM alpine:latest

WORKDIR /app

RUN apk add --no-cache ca-certificates

# Копируем бинарник
COPY --from=builder /app/server .

# Копируем веб-клиент
COPY --from=builder /app/web ./web

EXPOSE 8080

CMD ["./server"]
