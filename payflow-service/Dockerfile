FROM golang:1.21-alpine3.19 AS builder

# Security: Run as non-root
RUN adduser -D -g '' appuser

WORKDIR /app

# Install build dependencies and security updates
RUN apk update && apk upgrade && apk add --no-cache git ca-certificates tzdata

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source
COPY . .

# Generate protobuf (in production, pre-generate)
RUN apk add --no-cache protoc protobuf-dev
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.32.0
RUN go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.3.0

# Build with security flags
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags='-w -s -extldflags "-static"' \
    -a -installsuffix cgo \
    -o server cmd/server/main.go

# Final stage - distroless for minimal attack surface
FROM gcr.io/distroless/static-debian12:nonroot

# Copy binary
COPY --from=builder /app/server /server

# Use non-root user (65532:nonroot in distroless)
USER nonroot:nonroot

EXPOSE 50051

ENTRYPOINT ["/server"]
