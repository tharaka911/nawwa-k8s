# Stage 1: build a static, stripped Linux binary
FROM golang:1.24-alpine AS builder

WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/nawwa-k8s .

# Stage 2: lightweight runtime image (with shell for debugging)
FROM alpine:3.21

RUN adduser -D -u 10001 appuser

COPY --from=builder /out/nawwa-k8s /nawwa-k8s

USER appuser

EXPOSE 8080

ENTRYPOINT ["/nawwa-k8s"]
