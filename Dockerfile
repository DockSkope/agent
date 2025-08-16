# Stage 1: Build the Go binary
FROM golang:1.21-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy agent source code
COPY . .

# Build the agent binary with optimizations
RUN CGO_ENABLED=0 GOOS=linux go build \
    -a -installsuffix cgo \
    -ldflags="-w -s -X main.Version=${VERSION:-1.0.0}" \
    -o dockscope-agent

# Stage 2: Create a minimal runtime image
FROM alpine:3.18

# Install runtime dependencies
RUN apk add --no-cache \
    ca-certificates \
    tzdata \
    curl \
    && rm -rf /var/cache/apk/*

# Create non-root user
RUN addgroup -g 1001 -S dockscope && \
    adduser -u 1001 -S dockscope -G dockscope

WORKDIR /app

# Copy the built binary
COPY --from=builder /app/dockscope-agent .

# Copy configuration template
COPY env.example .env.example

# Create necessary directories
RUN mkdir -p /app/logs /app/data && \
    chown -R dockscope:dockscope /app

# Switch to non-root user
USER dockscope

# Expose the log API port
EXPOSE 8880

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD curl -f http://localhost:8880/health || exit 1

# Run the agent
CMD ["./dockscope-agent"]
