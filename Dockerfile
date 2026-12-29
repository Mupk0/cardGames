FROM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY swagger/ swagger/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/server

FROM alpine:3.25
RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 cardsgo
WORKDIR /app
COPY --from=server /server ./server
COPY --from=web /src/web/dist ./web/dist
USER cardsgo
ENV ENV=production HTTP_ADDR=0.0.0.0:8080
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s CMD wget -qO /dev/null http://127.0.0.1:8080/ready || exit 1
CMD ["./server"]
