# DockScope Agent - Production Deployment Guide

This guide covers deploying the DockScope agent in production environments with security, monitoring, and scalability considerations.

## 🏗️ Architecture Overview

```
┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐
│   Agent Host 1  │    │   Agent Host 2  │    │   Agent Host N  │
│                 │    │                 │    │                 │
│ ┌─────────────┐ │    │ ┌─────────────┐ │    │ ┌─────────────┐ │
│ │DockScope    │ │    │ │DockScope    │ │    │ │DockScope    │ │
│ │Agent        │ │    │ │Agent        │ │    │ │Agent        │ │
│ └─────────────┘ │    │ └─────────────┘ │    │ └─────────────┘ │
│                 │    │                 │    │                 │
│ ┌─────────────┐ │    │ ┌─────────────┐ │    │ ┌─────────────┐ │
│ │Docker       │ │    │ │Docker       │ │    │ │Docker       │ │
│ │Containers   │ │    │ │Containers   │ │    │ │Containers   │ │
│ └─────────────┘ │    │ └─────────────┘ │    │ └─────────────┘ │
└─────────────────┘    └─────────────────┘    └─────────────────┘
         │                       │                       │
         └───────────────────────┼───────────────────────┘
                                 │
                    ┌─────────────────┐
                    │  Central Server │
                    │                 │
                    │ ┌─────────────┐ │
                    │ │DockScope    │ │
                    │ │Server       │ │
                    │ └─────────────┘ │
                    └─────────────────┘
```

## 📋 Prerequisites

### System Requirements

- **OS**: Linux (Ubuntu 20.04+, CentOS 8+, RHEL 8+)
- **CPU**: 1+ cores (2+ recommended)
- **Memory**: 512MB+ RAM
- **Storage**: 1GB+ free space
- **Network**: Stable internet connection

### Software Requirements

- **Docker**: 20.10+ with API version 1.41+
- **Docker Compose**: 2.0+
- **curl**: For health checks
- **systemd**: For service management (optional)

### Network Requirements

- Outbound HTTPS access to central server
- Port 8880 available for agent API (optional)
- Firewall rules configured appropriately

## 🔧 Installation Methods

### Method 1: Automated Deployment (Recommended)

1. **Download and prepare**

   ```bash
   # Create agent directory
   mkdir -p /opt/dockscope-agent
   cd /opt/dockscope-agent

   # Copy agent files
   # (Copy all agent files to this directory)
   ```

2. **Configure the agent**

   ```bash
   cp env.example .env
   nano .env
   ```

3. **Deploy automatically**
   ```bash
   chmod +x deploy-agent.sh
   ./deploy-agent.sh
   ```

### Method 2: Manual Docker Deployment

1. **Build the image**

   ```bash
   docker build -t dockscope-agent:latest .
   ```

2. **Create configuration**

   ```bash
   cp env.example .env
   nano .env
   ```

3. **Run the container**
   ```bash
   docker run -d \
     --name dockscope-agent \
     --restart unless-stopped \
     --network host \
     -v /var/run/docker.sock:/var/run/docker.sock:ro \
     -v agent_logs:/app/logs \
     -v agent_data:/app/data \
     --env-file .env \
     dockscope-agent:latest
   ```

### Method 3: Systemd Service (Advanced)

1. **Create service file**

   ```bash
   sudo nano /etc/systemd/system/dockscope-agent.service
   ```

2. **Service configuration**

   ```ini
   [Unit]
   Description=DockScope Agent
   After=docker.service
   Requires=docker.service

   [Service]
   Type=oneshot
   RemainAfterExit=yes
   WorkingDirectory=/opt/dockscope-agent
   ExecStart=/usr/local/bin/docker-compose -f docker-compose.agent.yml up -d
   ExecStop=/usr/local/bin/docker-compose -f docker-compose.agent.yml down
   TimeoutStartSec=0

   [Install]
   WantedBy=multi-user.target
   ```

3. **Enable and start service**
   ```bash
   sudo systemctl daemon-reload
   sudo systemctl enable dockscope-agent
   sudo systemctl start dockscope-agent
   ```

## 🔒 Security Configuration

### Docker Socket Security

**Option 1: Read-only access (Recommended)**

```yaml
volumes:
  - /var/run/docker.sock:/var/run/docker.sock:ro
```

**Option 2: Docker group access**

```bash
# Add agent user to docker group
sudo usermod -aG docker dockscope

# Verify access
docker ps
```

### Network Security

1. **Firewall Configuration**

   ```bash
   # Allow outbound HTTPS
   sudo ufw allow out 443/tcp

   # Allow agent API (if needed)
   sudo ufw allow 8880/tcp
   ```

2. **Network Isolation**

   ```bash
   # Create isolated network
   docker network create --driver bridge dockscope-net

   # Use in docker-compose
   networks:
     - dockscope-net
   ```

### Authentication

1. **Generate secure token**

   ```bash
   # Generate random token
   openssl rand -hex 32

   # Use in .env
   AUTH_TOKEN=your-generated-token
   ```

2. **Rotate tokens regularly**

   ```bash
   # Update token
   nano .env

   # Restart agent
   docker-compose -f docker-compose.agent.yml restart
   ```

## 📊 Monitoring & Alerting

### Health Monitoring

1. **Built-in health checks**

   ```bash
   # Check agent health
   curl -f http://localhost:8880/health

   # Monitor with cron
   */5 * * * * curl -f http://localhost:8880/health || echo "Agent unhealthy"
   ```

2. **Prometheus metrics (Optional)**
   ```bash
   # Enable in .env
   ENABLE_PROMETHEUS_METRICS=true
   PROMETHEUS_PORT=9090
   ```

### Log Monitoring

1. **Log aggregation**

   ```bash
   # Forward logs to central logging
   docker-compose -f docker-compose.agent.yml logs -f | \
     logger -t dockscope-agent
   ```

2. **Log rotation**
   ```yaml
   logging:
     driver: 'json-file'
     options:
       max-size: '10m'
       max-file: '3'
   ```

### Alerting Setup

1. **Create monitoring script**

   ```bash
   #!/bin/bash
   # /opt/dockscope-agent/monitor.sh

   AGENT_URL="http://localhost:8880/health"
   ALERT_EMAIL="admin@company.com"

   if ! curl -f "$AGENT_URL" > /dev/null 2>&1; then
     echo "DockScope Agent is down!" | mail -s "Agent Alert" "$ALERT_EMAIL"
   fi
   ```

2. **Setup cron monitoring**
   ```bash
   # Add to crontab
   */2 * * * * /opt/dockscope-agent/monitor.sh
   ```

## 🔄 High Availability

### Multiple Agents

1. **Load balancing**

   ```bash
   # Configure multiple agents pointing to same server
   # Each with unique HOST_ID
   HOST_ID=server-01
   HOST_ID=server-02
   ```

2. **Failover configuration**
   ```bash
   # Use multiple server URLs
   CENTRAL_SERVER_URL=https://primary-server.com/agent/metrics
   CENTRAL_SERVER_URL_BACKUP=https://backup-server.com/agent/metrics
   ```

### Auto-restart Configuration

```yaml
restart: unless-stopped
# or
restart: always
```

## 📈 Performance Tuning

### Resource Optimization

1. **Memory limits**

   ```yaml
   deploy:
     resources:
       limits:
         memory: 256M
         cpus: '0.25'
   ```

2. **Collection frequency**

   ```bash
   # For high-traffic environments
   METRICS_INTERVAL=30

   # For low-traffic environments
   METRICS_INTERVAL=5
   ```

### Network Optimization

1. **Connection pooling**

   ```bash
   # Optimize for network latency
   HTTP_TIMEOUT=60
   RETRY_INTERVAL=120
   MAX_RETRIES=5
   ```

2. **Compression (if supported)**
   ```bash
   # Enable gzip compression
   ENABLE_COMPRESSION=true
   ```

## 🚨 Troubleshooting

### Common Issues

**1. Agent won't start**

```bash
# Check Docker socket
ls -la /var/run/docker.sock

# Check permissions
docker ps

# Check logs
docker-compose -f docker-compose.agent.yml logs
```

**2. Connection failures**

```bash
# Test network connectivity
curl -v $CENTRAL_SERVER_URL

# Check DNS resolution
nslookup your-server-domain.com

# Test with different timeout
curl --connect-timeout 30 $CENTRAL_SERVER_URL
```

**3. High resource usage**

```bash
# Monitor resource usage
docker stats dockscope-agent

# Check collection frequency
grep METRICS_INTERVAL .env
```

### Debug Mode

1. **Enable debug logging**

   ```bash
   # In .env
   LOG_LEVEL=debug
   ```

2. **Run in foreground**

   ```bash
   docker-compose -f docker-compose.agent.yml up
   ```

3. **Check detailed metrics**
   ```bash
   curl http://localhost:8880/metrics | jq
   ```

## 🔄 Maintenance

### Regular Maintenance

1. **Update agent**

   ```bash
   # Pull latest version
   git pull

   # Rebuild and restart
   ./deploy-agent.sh
   ```

2. **Clean up resources**

   ```bash
   # Remove old images
   docker image prune -f

   # Clean up logs
   docker system prune -f
   ```

3. **Backup configuration**
   ```bash
   # Backup .env file
   cp .env .env.backup.$(date +%Y%m%d)
   ```

### Monitoring Maintenance

1. **Check agent status**

   ```bash
   # Daily health check
   curl -f http://localhost:8880/health

   # Weekly metrics review
   curl http://localhost:8880/metrics | jq
   ```

2. **Review logs**

   ```bash
   # Check for errors
   docker-compose -f docker-compose.agent.yml logs --since=24h | grep ERROR

   # Check performance
   docker-compose -f docker-compose.agent.yml logs --since=24h | grep "metrics sent"
   ```

## 📋 Production Checklist

### Pre-deployment

- [ ] System requirements met
- [ ] Docker and Docker Compose installed
- [ ] Network connectivity verified
- [ ] Firewall rules configured
- [ ] Security tokens generated
- [ ] Configuration validated

### Deployment

- [ ] Agent deployed successfully
- [ ] Health checks passing
- [ ] Metrics being sent to server
- [ ] Logs accessible
- [ ] Resource usage acceptable
- [ ] Monitoring configured

### Post-deployment

- [ ] Alerting configured
- [ ] Backup procedures in place
- [ ] Update procedures documented
- [ ] Team trained on maintenance
- [ ] Documentation updated
- [ ] Performance baseline established

## 🆘 Support

### Getting Help

1. **Check logs first**

   ```bash
   docker-compose -f docker-compose.agent.yml logs -f
   ```

2. **Verify configuration**

   ```bash
   cat .env
   curl http://localhost:8880/health
   ```

3. **Collect diagnostic information**

   ```bash
   # Create diagnostic bundle
   docker inspect dockscope-agent > agent-info.json
   docker-compose -f docker-compose.agent.yml logs > agent-logs.txt
   curl http://localhost:8880/metrics > agent-metrics.json
   ```

4. **Contact support with**
   - Agent version
   - Host OS and Docker version
   - Configuration (without secrets)
   - Error logs
   - Diagnostic information

---

**Version**: 1.0.0  
**Last Updated**: January 2024
