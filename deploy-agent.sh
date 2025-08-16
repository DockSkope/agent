#!/bin/bash

# DockScope Agent Deployment Script
set -e

echo "🚀 Starting DockScope Agent Deployment..."

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Function to print colored output
print_status() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

print_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

# Check if Docker is installed and running
if ! command -v docker &> /dev/null; then
    print_error "Docker is not installed. Please install Docker first."
    exit 1
fi

if ! docker info &> /dev/null; then
    print_error "Docker is not running. Please start Docker first."
    exit 1
fi

# Check if Docker Compose is available
if ! command -v docker-compose &> /dev/null; then
    print_error "Docker Compose is not installed. Please install Docker Compose first."
    exit 1
fi

print_status "Docker and Docker Compose are available"

# Check if .env file exists
if [ ! -f ".env" ]; then
    print_error ".env file not found!"
    print_status "Please copy env.example to .env and configure it:"
    echo "  cp env.example .env"
    echo "  nano .env"
    exit 1
fi

# Validate required environment variables
print_status "Validating configuration..."

# Source the .env file to check variables
source .env

if [ -z "$HOST_ID" ]; then
    print_error "HOST_ID is not set in .env file"
    exit 1
fi

if [ -z "$CENTRAL_SERVER_URL" ]; then
    print_error "CENTRAL_SERVER_URL is not set in .env file"
    exit 1
fi

if [ -z "$AUTH_TOKEN" ]; then
    print_error "AUTH_TOKEN is not set in .env file"
    exit 1
fi

print_status "Configuration validation passed"

# Check Docker socket access
if [ ! -S /var/run/docker.sock ]; then
    print_error "Docker socket not found at /var/run/docker.sock"
    exit 1
fi

# Check Docker socket permissions
if ! docker ps > /dev/null 2>&1; then
    print_warning "Cannot access Docker socket. You may need to run as root or add user to docker group."
    print_info "To add user to docker group: sudo usermod -aG docker $USER"
    print_info "Then logout and login again."
    exit 1
fi

print_status "Docker socket access confirmed"

# Stop existing agent if running
print_status "Stopping existing agent..."
docker-compose -f docker-compose.agent.yml down --remove-orphans 2>/dev/null || true

# Build and start agent
print_status "Building and starting DockScope agent..."
docker-compose -f docker-compose.agent.yml build --no-cache
docker-compose -f docker-compose.agent.yml up -d

# Wait for agent to be ready
print_status "Waiting for agent to be ready..."
sleep 10

# Check if agent is running
if docker-compose -f docker-compose.agent.yml ps | grep -q "Up"; then
    print_status "Agent is running successfully!"
else
    print_error "Agent failed to start. Check logs with: docker-compose -f docker-compose.agent.yml logs"
    exit 1
fi

# Health check
print_status "Performing health check..."
if curl -f http://localhost:8880/health > /dev/null 2>&1; then
    print_status "Health check passed! Agent is running on http://localhost:8880"
else
    print_warning "Health check failed. Agent might still be starting up."
    print_status "You can check the status with: docker-compose -f docker-compose.agent.yml logs"
fi

# Display agent information
print_info "Agent Information:"
echo "  Host ID: $HOST_ID"
echo "  Server URL: $CENTRAL_SERVER_URL"
echo "  Health Check: http://localhost:8880/health"
echo "  Metrics: http://localhost:8880/metrics"

# Display useful commands
echo ""
print_status "Deployment completed! Useful commands:"
echo "  View logs: docker-compose -f docker-compose.agent.yml logs -f"
echo "  Stop agent: docker-compose -f docker-compose.agent.yml down"
echo "  Restart agent: docker-compose -f docker-compose.agent.yml restart"
echo "  Update agent: git pull && ./deploy-agent.sh"
echo "  Check health: curl http://localhost:8880/health"
echo "  View metrics: curl http://localhost:8880/metrics"
echo ""
print_status "Agent is now collecting metrics and sending them to: $CENTRAL_SERVER_URL" 