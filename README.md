# DockScope Agent

A production-ready, lightweight agent for collecting Docker container metrics and logs from remote hosts and sending them to the central DockScope server.

## 🚀 Features

### Core Functionality

- **Real-time Metrics Collection**: CPU, memory, network, and disk usage
- **Container Log Streaming**: Access container logs remotely
- **Health Monitoring**: Built-in health checks and status monitoring
- **Automatic Retry Logic**: Resilient connection handling with configurable retries
- **Graceful Shutdown**: Proper cleanup on termination

### Production Features

- **Security**: Non-root user, read-only Docker socket access
- **Resource Management**: Configurable resource limits and timeouts
- **Logging**: Structured logging with rotation
- **Monitoring**: Built-in metrics endpoint for agent monitoring
- **Configuration**: Environment-based configuration with validation

### Enhanced Metrics

- CPU usage percentage
- Memory usage (MB and percentage)
- Network I/O (RX/TX)
- Disk I/O (read/write)
- Container status and restart count
- Host information (OS, architecture, CPU cores)

## 📋 Requirements

- Docker Engine 20.10+
- Docker Compose 2.0+
- Network access to central DockScope server
- Docker socket access (read-only recommended)

## 🛠️ Installation

### Quick Start

1. **Clone or download the agent files**

   ```bash
   # If you have the full repository
   cd agent/

   # Or create agent directory and copy files
   mkdir dockscope-agent && cd dockscope-agent
   ```

2. **Configure the agent**

   ```bash
   cp env.example .env
   nano .env
   ```

3. **Deploy the agent**
   ```bash
   ./deploy-agent.sh
   ```

### Manual Deployment

1. **Build the agent**

   ```bash
   docker-compose -f docker-compose.agent.yml build
   ```

2. **Start the agent**

   ```bash
   docker-compose -f docker-compose.agent.yml up -d
   ```

3. **Check status**
   ```bash
   docker-compose -f docker-compose.agent.yml logs -f
   ```

## ⚙️ Configuration

### Required Environment Variables

| Variable             | Description                                   | Example                                 |
| -------------------- | --------------------------------------------- | --------------------------------------- |
| `HOST_ID`            | Unique identifier for this host               | `agent-node-1`                          |
| `CENTRAL_SERVER_URL` | URL of the central DockScope server           | `https://your-server.com/agent/metrics` |
| `AUTH_TOKEN`         | Authentication token for server communication | `your-secret-token`                     |

### Optional Configuration

| Variable              | Default | Description                              |
| --------------------- | ------- | ---------------------------------------- |
| `METRICS_INTERVAL`    | `10`    | Seconds between metrics collection       |
| `RETRY_INTERVAL`      | `30`    | Seconds between retry attempts           |
| `MAX_RETRIES`         | `3`     | Maximum retry attempts                   |
| `HTTP_TIMEOUT`        | `30`    | HTTP request timeout (seconds)           |
| `LOG_LEVEL`           | `info`  | Logging level (debug, info, warn, error) |
| `LOG_SERVER_PORT`     | `8880`  | Port for agent's log API                 |
| `ENABLE_LOG_SERVER`   | `true`  | Enable log server                        |
| `ENABLE_METRICS`      | `true`  | Enable metrics collection                |
| `ENABLE_HEALTH_CHECK` | `true`  | Enable health monitoring                 |

### Example Configuration

```bash
# Required
HOST_ID=production-server-01
CENTRAL_SERVER_URL=https://dockscope.company.com/agent/metrics
AUTH_TOKEN=your-secure-auth-token-here

# Optional - Performance
METRICS_INTERVAL=15
RETRY_INTERVAL=60
MAX_RETRIES=5
HTTP_TIMEOUT=45

# Optional - Features
ENABLE_LOG_SERVER=true
ENABLE_METRICS=true
ENABLE_HEALTH_CHECK=true
LOG_LEVEL=info
```

## 🔧 API Endpoints

The agent exposes several HTTP endpoints for monitoring and management:

### Health Check

```bash
GET http://localhost:8880/health
```

Returns agent health status and Docker connectivity.

**Response:**

```json
{
  "status": "healthy",
  "version": "1.0.0",
  "uptime": "2h30m15s",
  "docker_healthy": true,
  "last_metrics": "2024-01-15T10:30:00Z",
  "last_logs": "2024-01-15T10:29:45Z",
  "metrics_sent": 150,
  "error_count": 0
}
```

### Agent Metrics

```bash
GET http://localhost:8880/metrics
```

Returns internal agent metrics and statistics.

### Container Logs

```bash
GET http://localhost:8880/logs?id=container_id&tail=100
```

Returns container logs (requires authentication).

**Parameters:**

- `id`: Container ID (required)
- `tail`: Number of lines to return (default: 100)
- `since`: Start time filter
- `until`: End time filter

## 📊 Monitoring

### Health Checks

The agent includes built-in health checks:

```bash
# Docker health check
docker inspect dockscope-agent | jq '.[0].State.Health'

# Manual health check
curl -f http://localhost:8880/health
```

### Metrics Collection

Monitor agent performance:

```bash
# View agent metrics
curl http://localhost:8880/metrics

# Check Docker connectivity
docker exec dockscope-agent curl -f http://localhost:8880/health
```

### Log Monitoring

```bash
# View agent logs
docker-compose -f docker-compose.agent.yml logs -f

# View recent logs
docker-compose -f docker-compose.agent.yml logs --tail=100
```

## 🔒 Security

### Docker Socket Access

The agent requires access to the Docker socket to collect metrics. For security:

1. **Use read-only access** (default in docker-compose)
2. **Limit container capabilities**
3. **Run as non-root user** (default)

### Network Security

- Use HTTPS for central server communication
- Implement proper firewall rules
- Use authentication tokens

### Container Security

The agent container includes:

- Non-root user execution
- Read-only Docker socket access
- Resource limits
- Security options

## 🚨 Troubleshooting

### Common Issues

**1. Docker Socket Access Denied**

```bash
# Add user to docker group
sudo usermod -aG docker $USER
# Logout and login again
```

**2. Agent Won't Start**

```bash
# Check configuration
cat .env

# Check logs
docker-compose -f docker-compose.agent.yml logs

# Validate Docker access
docker ps
```

**3. Connection to Central Server Fails**

```bash
# Test connectivity
curl -v $CENTRAL_SERVER_URL

# Check authentication
curl -H "Authorization: Bearer $AUTH_TOKEN" $CENTRAL_SERVER_URL
```

**4. High Resource Usage**

```bash
# Check resource limits in docker-compose.agent.yml
# Adjust METRICS_INTERVAL if needed
```

### Debug Mode

Enable debug logging:

```bash
# In .env file
LOG_LEVEL=debug
```

### Manual Testing

```bash
# Test metrics collection
docker exec dockscope-agent ./dockscope-agent

# Test log server
curl http://localhost:8880/health
```

## 📈 Performance Tuning

### Resource Optimization

Adjust resource limits in `docker-compose.agent.yml`:

```yaml
deploy:
  resources:
    limits:
      memory: 256M # Reduce if needed
      cpus: '0.25' # Reduce if needed
```

### Collection Frequency

For high-traffic environments:

```bash
# Increase interval to reduce load
METRICS_INTERVAL=30
```

### Network Optimization

```bash
# Increase timeout for slow networks
HTTP_TIMEOUT=60
RETRY_INTERVAL=120
```

## 🔄 Updates

### Update Agent

```bash
# Pull latest changes
git pull

# Rebuild and restart
./deploy-agent.sh
```

### Rollback

```bash
# Stop current agent
docker-compose -f docker-compose.agent.yml down

# Start previous version
docker-compose -f docker-compose.agent.yml up -d
```

## 📝 Logs

### Log Locations

- **Container logs**: `docker-compose -f docker-compose.agent.yml logs`
- **Application logs**: Mounted to `/app/logs` in container
- **Docker logs**: `docker logs dockscope-agent`

### Log Rotation

Logs are automatically rotated with:

- Max size: 10MB
- Max files: 3

## 🤝 Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Test thoroughly
5. Submit a pull request

## 📄 License

This project is licensed under the MIT License - see the LICENSE file for details.

## 🆘 Support

For issues and questions:

1. Check the troubleshooting section
2. Review the logs
3. Open an issue on GitHub
4. Contact the development team

---

**Version**: 1.0.0  
**Last Updated**: January 2024
