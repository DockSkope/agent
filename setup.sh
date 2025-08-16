#!/bin/bash

# DockScope Agent Setup Script

set -e

echo "🐳 DockScope Agent Setup"
echo "========================"

# Check if Go is installed
if ! command -v go &> /dev/null; then
    echo "❌ Go is not installed. Please install Go 1.21 or later."
    exit 1
fi

# Check if Docker is running
if ! docker info &> /dev/null; then
    echo "❌ Docker is not running. Please start Docker daemon."
    exit 1
fi

echo "✅ Prerequisites check passed"

# Build the agent
echo "🔨 Building agent..."
go mod tidy
go build -o dockscope-agent

if [ ! -f "dockscope-agent" ]; then
    echo "❌ Failed to build agent"
    exit 1
fi

echo "✅ Agent built successfully"

# Setup environment file
if [ ! -f ".env" ]; then
    echo "📝 Creating environment file..."
    cp env.example .env
    echo "✅ Environment file created. Please edit .env with your configuration:"
    echo "   - HOST_ID: Your host identifier"
    echo "   - CENTRAL_SERVER_URL: Your DockScope server URL"
    echo "   - AUTH_TOKEN: Your authentication token"
else
    echo "✅ Environment file already exists"
fi

# Check if .env is configured
if grep -q "your-auth-token-here" .env; then
    echo "⚠️  Please configure your .env file before running the agent"
    echo "   Edit .env and set:"
    echo "   - HOST_ID=your-host-name"
    echo "   - CENTRAL_SERVER_URL=http://your-dockscope-server:9448/agent/metrics"
    echo "   - AUTH_TOKEN=your-secure-auth-token"
    echo ""
    echo "Then run: ./dockscope-agent"
else
    echo "✅ Environment appears to be configured"
    echo ""
    echo "🚀 To start the agent, run:"
    echo "   ./dockscope-agent"
    echo ""
    echo "Or use Docker Compose:"
    echo "   docker-compose -f docker-compose.agent.yml up -d"
fi

echo ""
echo "📚 For more information, see README.md" 