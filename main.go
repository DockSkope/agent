package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"runtime"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/client"
	"github.com/joho/godotenv"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/net"
)

// Configuration structure
type Config struct {
	HostID            string
	ServerURL         string
	AuthToken         string
	DockerHost        string
	LogLevel          string
	MetricsInterval   time.Duration
	RetryInterval     time.Duration
	MaxRetries        int
	HTTPTimeout       time.Duration
	LogServerPort     string
	EnableLogServer   bool
	EnableMetrics     bool
	EnableHealthCheck bool
}

// Agent metrics for monitoring
type AgentMetrics struct {
	StartTime         time.Time
	LastMetricsSent   time.Time
	LastLogsSent      time.Time
	MetricsSentCount  int64
	LogsSentCount     int64
	ErrorCount        int64
	RetryCount        int64
	Uptime            time.Duration
	Status            string
}

// Enhanced container metrics
type ContainerMetrics struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Image         string    `json:"image"`
	CPUPercent    float64   `json:"cpu_percent"`
	MemoryMB      float64   `json:"memory_mb"`
	MemoryPercent float64   `json:"memory_percent"`
	NetworkRx     float64   `json:"network_rx"`
	NetworkTx     float64   `json:"network_tx"`
	DiskRead      float64   `json:"disk_read"`
	DiskWrite     float64   `json:"disk_write"`
	RestartCount  int       `json:"restart_count"`
	Status        string    `json:"status"`
	Created       time.Time `json:"created"`
	Timestamp     time.Time `json:"timestamp"`
	// New fields for enhanced container information
	Ports         []string  `json:"ports,omitempty"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
	State         string    `json:"state,omitempty"`
}

// Enhanced agent payload
type AgentPayload struct {
	HostID      string             `json:"host_id"`
	Containers  []ContainerMetrics `json:"containers"`
	Timestamp   string             `json:"timestamp"`
	AgentInfo   AgentInfo          `json:"agent_info"`
	HostInfo    HostInfo           `json:"host_info"`
}

// Agent information
type AgentInfo struct {
	Version     string    `json:"version"`
	StartTime   time.Time `json:"start_time"`
	Uptime      string    `json:"uptime"`
	Status      string    `json:"status"`
	MetricsSent int64     `json:"metrics_sent"`
	ErrorCount  int64     `json:"error_count"`
}

// System metrics for agent
type SystemMetrics struct {
	Timestamp time.Time `json:"timestamp"`
	HostID    string    `json:"host_id"`
	CPU       CPUMetrics    `json:"cpu"`
	Memory    MemoryMetrics `json:"memory"`
	Disk      DiskMetrics   `json:"disk"`
	Network   NetworkMetrics `json:"network"`
}

type CPUMetrics struct {
	UsagePercent float64   `json:"usage_percent"`
	CoreCount    int       `json:"core_count"`
	LoadAverage  []float64 `json:"load_average"`
}

type MemoryMetrics struct {
	Total       uint64  `json:"total"`
	Used        uint64  `json:"used"`
	Free        uint64  `json:"free"`
	UsagePercent float64 `json:"usage_percent"`
}

type DiskMetrics struct {
	Total       uint64  `json:"total"`
	Used        uint64  `json:"used"`
	Free        uint64  `json:"free"`
	UsagePercent float64 `json:"usage_percent"`
	ReadBytes   uint64  `json:"read_bytes"`
	WriteBytes  uint64  `json:"write_bytes"`
}

type NetworkMetrics struct {
	BytesSent   uint64 `json:"bytes_sent"`
	BytesRecv   uint64 `json:"bytes_recv"`
	PacketsSent uint64 `json:"packets_sent"`
	PacketsRecv uint64 `json:"packets_recv"`
}

// Host information
type HostInfo struct {
	Hostname    string `json:"hostname"`
	OS          string `json:"os"`
	Architecture string `json:"architecture"`
	CPUCores    int    `json:"cpu_cores"`
	TotalMemory int64  `json:"total_memory"`
}

// Global variables
var (
	config      *Config
	agentMetrics AgentMetrics
	metricsMutex sync.RWMutex
	httpClient   *http.Client
	dockerClient *client.Client
	ctx          context.Context
	cancel       context.CancelFunc
)

const (
	Version = "1.0.0"
)

func init() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("⚠️ No .env file found, using system environment variables")
	}

	// Initialize configuration
	config = loadConfig()

	// Initialize HTTP client with timeouts and TLS config
	httpClient = &http.Client{
		Timeout: config.HTTPTimeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: false, // Set to true only for development
			},
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 10,
			IdleConnTimeout:     90 * time.Second,
		},
	}

	// Initialize Docker client
	var err error
	dockerClient, err = client.NewClientWithOpts(
		client.FromEnv,
		client.WithAPIVersionNegotiation(),
		client.WithHost(config.DockerHost),
	)
	if err != nil {
		log.Fatalf("Failed to create Docker client: %v", err)
	}

	// Initialize context with cancellation
	ctx, cancel = context.WithCancel(context.Background())

	// Initialize agent metrics
	agentMetrics = AgentMetrics{
		StartTime: time.Now(),
		Status:    "starting",
	}
}

func loadConfig() *Config {
	metricsInterval, _ := strconv.Atoi(getEnv("METRICS_INTERVAL", "10"))
	retryInterval, _ := strconv.Atoi(getEnv("RETRY_INTERVAL", "30"))
	maxRetries, _ := strconv.Atoi(getEnv("MAX_RETRIES", "3"))
	httpTimeout, _ := strconv.Atoi(getEnv("HTTP_TIMEOUT", "30"))
	enableLogServer := getEnv("ENABLE_LOG_SERVER", "true") == "true"
	enableMetrics := getEnv("ENABLE_METRICS", "true") == "true"
	enableHealthCheck := getEnv("ENABLE_HEALTH_CHECK", "true") == "true"

	return &Config{
		HostID:            getEnv("HOST_ID", getLocalIP()),
		ServerURL:         getEnv("CENTRAL_SERVER_URL", "http://localhost:9448/agent/metrics"),
		AuthToken:         getEnv("AUTH_TOKEN", ""),
		DockerHost:        getEnv("DOCKER_HOST", "unix:///var/run/docker.sock"),
		LogLevel:          getEnv("LOG_LEVEL", "info"),
		MetricsInterval:   time.Duration(metricsInterval) * time.Second,
		RetryInterval:     time.Duration(retryInterval) * time.Second,
		MaxRetries:        maxRetries,
		HTTPTimeout:       time.Duration(httpTimeout) * time.Second,
		LogServerPort:     getEnv("LOG_SERVER_PORT", "8880"),
		EnableLogServer:   enableLogServer,
		EnableMetrics:     enableMetrics,
		EnableHealthCheck: enableHealthCheck,
	}
}

func main() {
	log.Printf("🚀 Starting DockScope Agent v%s", Version)
	log.Printf("Host ID: %s", config.HostID)
	log.Printf("Server URL: %s", config.ServerURL)
	log.Printf("Metrics Interval: %v", config.MetricsInterval)

	// Validate configuration
	if err := validateConfig(); err != nil {
		log.Fatalf("Configuration error: %v", err)
	}

	// Start background services
	if config.EnableLogServer {
		go startLogServer()
	}

	if config.EnableHealthCheck {
		go startHealthCheck()
	}

	// Start metrics collection
	if config.EnableMetrics {
		go startMetricsCollection()
	}

	// Handle graceful shutdown
	setupGracefulShutdown()

	// Keep main thread alive
	select {}
}

func validateConfig() error {
	if config.AuthToken == "" {
		return fmt.Errorf("AUTH_TOKEN is required")
	}
	if config.ServerURL == "" {
		return fmt.Errorf("CENTRAL_SERVER_URL is required")
	}
	return nil
}

func setupGracefulShutdown() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("🛑 Received shutdown signal, gracefully stopping...")
		
		// Update status
		metricsMutex.Lock()
		agentMetrics.Status = "shutting_down"
		metricsMutex.Unlock()

		// Cancel context
		cancel()

		// Close Docker client
		if dockerClient != nil {
			dockerClient.Close()
		}

		log.Println("✅ Agent stopped gracefully")
		os.Exit(0)
	}()
}

func startMetricsCollection() {
	ticker := time.NewTicker(config.MetricsInterval)
	defer ticker.Stop()

	// Send initial metrics
	sendMetricsWithRetry()
	sendSystemMetricsWithRetry()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sendMetricsWithRetry()
			sendSystemMetricsWithRetry()
		}
	}
}

func sendMetricsWithRetry() {
	for attempt := 0; attempt <= config.MaxRetries; attempt++ {
		if err := sendMetrics(); err != nil {
			metricsMutex.Lock()
			agentMetrics.ErrorCount++
			agentMetrics.RetryCount++
			metricsMutex.Unlock()

			log.Printf("❌ Failed to send metrics (attempt %d/%d): %v", attempt+1, config.MaxRetries+1, err)
			
			if attempt < config.MaxRetries {
				time.Sleep(config.RetryInterval)
				continue
			}
		} else {
			metricsMutex.Lock()
			agentMetrics.MetricsSentCount++
			agentMetrics.LastMetricsSent = time.Now()
			agentMetrics.Status = "running"
			metricsMutex.Unlock()
			return
		}
	}
}

func sendSystemMetricsWithRetry() {
	for attempt := 0; attempt <= config.MaxRetries; attempt++ {
		if err := sendSystemMetrics(config); err != nil {
			log.Printf("❌ Failed to send system metrics (attempt %d/%d): %v", attempt+1, config.MaxRetries+1, err)
			
			if attempt < config.MaxRetries {
				time.Sleep(config.RetryInterval)
				continue
			}
		} else {
			log.Printf("✅ System metrics sent successfully")
			return
		}
	}
}

func sendMetrics() error {
	payload := collectMetrics()
	
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %v", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", config.ServerURL, bytes.NewBuffer(body))
	if err != nil {
		return fmt.Errorf("failed to create request: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+config.AuthToken)
	req.Header.Set("User-Agent", "DockScope-Agent/"+Version)

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server returned status %d: %s", resp.StatusCode, string(respBody))
	}

	log.Printf("✅ Sent metrics for %d containers from Host: %s", len(payload.Containers), config.HostID)
	return nil
}

func collectMetrics() AgentPayload {
	containers, err := dockerClient.ContainerList(ctx, types.ContainerListOptions{All: false})
	if err != nil {
		log.Printf("❌ Failed to list containers: %v", err)
		return AgentPayload{HostID: config.HostID}
	}

	var metrics []ContainerMetrics
	for _, container := range containers {
		metric, err := collectContainerMetrics(container)
		if err != nil {
			log.Printf("❌ Failed to collect metrics for container %s: %v", container.ID, err)
			continue
		}
		metrics = append(metrics, metric)
	}

	// Get host information
	hostInfo := getHostInfo()

	// Get agent information
	metricsMutex.RLock()
	agentInfo := AgentInfo{
		Version:     Version,
		StartTime:   agentMetrics.StartTime,
		Uptime:      time.Since(agentMetrics.StartTime).String(),
		Status:      agentMetrics.Status,
		MetricsSent: agentMetrics.MetricsSentCount,
		ErrorCount:  agentMetrics.ErrorCount,
	}
	metricsMutex.RUnlock()

	return AgentPayload{
		HostID:     config.HostID,
		Containers: metrics,
		Timestamp:  time.Now().Format(time.RFC3339),
		AgentInfo:  agentInfo,
		HostInfo:   hostInfo,
	}
}

func collectContainerMetrics(container types.Container) (ContainerMetrics, error) {
	stats, err := dockerClient.ContainerStats(ctx, container.ID, false)
	if err != nil {
		return ContainerMetrics{}, err
	}
	defer stats.Body.Close()

	var containerStats types.StatsJSON
	if err := json.NewDecoder(stats.Body).Decode(&containerStats); err != nil {
		return ContainerMetrics{}, err
	}

	// Get container details
	containerInfo, err := dockerClient.ContainerInspect(ctx, container.ID)
	if err != nil {
		return ContainerMetrics{}, err
	}

	// Get the full image name with tag
	fullImageName := containerInfo.Config.Image
	// If it's just the base name without tag, append latest
	if !strings.Contains(fullImageName, ":") && !strings.Contains(fullImageName, "@") {
		fullImageName = fullImageName + ":latest"
	}

	cpu := calculateCPUPercent(containerStats)
	memoryMB := float64(containerStats.MemoryStats.Usage) / (1024 * 1024)
	memoryPercent := calculateMemoryPercent(containerStats)
	networkRx := float64(containerStats.Networks["eth0"].RxBytes) / (1024 * 1024) // MB
	networkTx := float64(containerStats.Networks["eth0"].TxBytes) / (1024 * 1024) // MB
	diskRead := float64(containerStats.StorageStats.ReadSizeBytes) / (1024 * 1024) // MB
	diskWrite := float64(containerStats.StorageStats.WriteSizeBytes) / (1024 * 1024) // MB

	name := strings.TrimPrefix(container.Names[0], "/")

	// Extract port information
	var ports []string
	for _, port := range container.Ports {
		if port.PublicPort > 0 {
			portStr := fmt.Sprintf("%d:%d/%s", port.PublicPort, port.PrivatePort, port.Type)
			ports = append(ports, portStr)
		} else {
			portStr := fmt.Sprintf("%d/%s", port.PrivatePort, port.Type)
			ports = append(ports, portStr)
		}
	}

	// Extract timing information
	var startedAt, finishedAt *time.Time
	if containerInfo.State.StartedAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, containerInfo.State.StartedAt); err == nil {
			startedAt = &t
		}
	}
	if containerInfo.State.FinishedAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, containerInfo.State.FinishedAt); err == nil {
			finishedAt = &t
		}
	}

	return ContainerMetrics{
		ID:            container.ID,
		Name:          name,
		Image:         fullImageName,
		CPUPercent:    cpu,
		MemoryMB:      memoryMB,
		MemoryPercent: memoryPercent,
		NetworkRx:     networkRx,
		NetworkTx:     networkTx,
		DiskRead:      diskRead,
		DiskWrite:     diskWrite,
		RestartCount:  containerInfo.RestartCount,
		Status:        containerInfo.State.Status,
		Created:       time.Now(), // Using current time as fallback
		Timestamp:     time.Now(),
		// New fields
		Ports:         ports,
		StartedAt:     startedAt,
		FinishedAt:    finishedAt,
		State:         containerInfo.State.Status,
	}, nil
}

func calculateCPUPercent(stats types.StatsJSON) float64 {
	cpuDelta := float64(stats.CPUStats.CPUUsage.TotalUsage - stats.PreCPUStats.CPUUsage.TotalUsage)
	systemDelta := float64(stats.CPUStats.SystemUsage - stats.PreCPUStats.SystemUsage)
	if systemDelta > 0 && cpuDelta > 0 {
		return (cpuDelta / systemDelta) * float64(len(stats.CPUStats.CPUUsage.PercpuUsage)) * 100.0
	}
	return 0.0
}

func calculateMemoryPercent(stats types.StatsJSON) float64 {
	if stats.MemoryStats.Limit > 0 {
		return float64(stats.MemoryStats.Usage) / float64(stats.MemoryStats.Limit) * 100.0
	}
	return 0.0
}

func startLogServer() {
	mux := http.NewServeMux()
	mux.HandleFunc("/logs", logHandler)
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/metrics", agentMetricsHandler)

	server := &http.Server{
		Addr:         ":" + config.LogServerPort,
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("📊 Agent log API running on :%s", config.LogServerPort)
	
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("❌ Log server error: %v", err)
		}
	}()

	// Graceful shutdown for log server
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdownCtx)
	}()
}

func logHandler(w http.ResponseWriter, r *http.Request) {
	// Validate authentication
	if r.Header.Get("Authorization") != "Bearer "+config.AuthToken {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	containerID := r.URL.Query().Get("id")
	if containerID == "" {
		http.Error(w, "Missing container ID", http.StatusBadRequest)
		return
	}

	// Parse query parameters
	tail := r.URL.Query().Get("tail")
	if tail == "" {
		tail = "100"
	}

	since := r.URL.Query().Get("since")
	until := r.URL.Query().Get("until")

	// Build log options
	logOptions := types.ContainerLogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Tail:       tail,
	}

	if since != "" {
		logOptions.Since = since
	}
	if until != "" {
		logOptions.Until = until
	}

	reader, err := dockerClient.ContainerLogs(ctx, containerID, logOptions)
	if err != nil {
		http.Error(w, "Failed to fetch logs: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer reader.Close()

	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("Cache-Control", "no-cache")
	
	// Stream logs
	io.Copy(w, reader)

	// Update metrics
	metricsMutex.Lock()
	agentMetrics.LogsSentCount++
	agentMetrics.LastLogsSent = time.Now()
	metricsMutex.Unlock()
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	// Check Docker connectivity
	_, err := dockerClient.Ping(ctx)
	dockerHealthy := err == nil

	metricsMutex.RLock()
	uptime := time.Since(agentMetrics.StartTime)
	metricsMutex.RUnlock()

	health := map[string]interface{}{
		"status":        "healthy",
		"version":       Version,
		"uptime":        uptime.String(),
		"docker_healthy": dockerHealthy,
		"last_metrics":  agentMetrics.LastMetricsSent,
		"last_logs":     agentMetrics.LastLogsSent,
		"metrics_sent":  agentMetrics.MetricsSentCount,
		"error_count":   agentMetrics.ErrorCount,
	}

	if !dockerHealthy {
		health["status"] = "degraded"
		w.WriteHeader(http.StatusServiceUnavailable)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(health)
}

func agentMetricsHandler(w http.ResponseWriter, r *http.Request) {
	metricsMutex.RLock()
	defer metricsMutex.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(agentMetrics)
}

func startHealthCheck() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Check Docker connectivity
			_, err := dockerClient.Ping(ctx)
			if err != nil {
				log.Printf("⚠️ Docker connectivity issue: %v", err)
				metricsMutex.Lock()
				agentMetrics.Status = "degraded"
				metricsMutex.Unlock()
			} else {
				metricsMutex.Lock()
				agentMetrics.Status = "running"
				metricsMutex.Unlock()
			}
		}
	}
}

func getHostInfo() HostInfo {
	hostname, _ := os.Hostname()
	
	return HostInfo{
		Hostname:     hostname,
		OS:           runtime.GOOS,
		Architecture: runtime.GOARCH,
		CPUCores:     runtime.NumCPU(),
		TotalMemory:  getTotalMemory(),
	}
}

func getTotalMemory() int64 {
	// This is a simplified version - in production you might want to use syscall
	return 0 // Placeholder
}

// collectSystemMetrics gathers current system performance data
func collectSystemMetrics(hostID string) (*SystemMetrics, error) {
	metrics := &SystemMetrics{
		Timestamp: time.Now(),
		HostID:    hostID,
	}

	// CPU metrics
	cpuPercent, err := cpu.Percent(0, false)
	if err != nil {
		log.Printf("Error getting CPU usage: %v", err)
	} else if len(cpuPercent) > 0 {
		metrics.CPU.UsagePercent = cpuPercent[0]
	}

	cpuCount, err := cpu.Counts(false)
	if err != nil {
		log.Printf("Error getting CPU count: %v", err)
	} else {
		metrics.CPU.CoreCount = cpuCount
	}

	// Memory metrics
	memInfo, err := mem.VirtualMemory()
	if err != nil {
		log.Printf("Error getting memory info: %v", err)
	} else {
		metrics.Memory.Total = memInfo.Total
		metrics.Memory.Used = memInfo.Used
		metrics.Memory.Free = memInfo.Free
		metrics.Memory.UsagePercent = memInfo.UsedPercent
	}

	// Disk metrics
	diskInfo, err := disk.Usage("/")
	if err != nil {
		log.Printf("Error getting disk info: %v", err)
	} else {
		metrics.Disk.Total = diskInfo.Total
		metrics.Disk.Used = diskInfo.Used
		metrics.Disk.Free = diskInfo.Free
		metrics.Disk.UsagePercent = diskInfo.UsedPercent
	}

	// Network metrics
	netStats, err := net.IOCounters(false)
	if err != nil {
		log.Printf("Error getting network stats: %v", err)
	} else if len(netStats) > 0 {
		metrics.Network.BytesSent = netStats[0].BytesSent
		metrics.Network.BytesRecv = netStats[0].BytesRecv
		metrics.Network.PacketsSent = netStats[0].PacketsSent
		metrics.Network.PacketsRecv = netStats[0].PacketsRecv
	}

	return metrics, nil
}

// sendSystemMetrics sends system metrics to the master
func sendSystemMetrics(config *Config) error {
	metrics, err := collectSystemMetrics(config.HostID)
	if err != nil {
		return fmt.Errorf("failed to collect system metrics: %v", err)
	}

	jsonData, err := json.Marshal(metrics)
	if err != nil {
		return fmt.Errorf("failed to marshal system metrics: %v", err)
	}

	url := fmt.Sprintf("%s/agent/system-metrics", config.ServerURL)
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create request: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if config.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+config.AuthToken)
	}

	client := &http.Client{
		Timeout: config.HTTPTimeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send system metrics: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server returned status %d: %s", resp.StatusCode, string(body))
	}

	log.Printf("✅ System metrics sent successfully")
	return nil
}

func getLocalIP() string {
	// Try multiple methods to get local IP
	methods := []func() string{
		getPublicIP,
		getLocalIPFromInterface,
		func() string { return "unknown-host" },
	}

	for _, method := range methods {
		if ip := method(); ip != "" && ip != "unknown-host" {
			return ip
		}
	}
	return "unknown-host"
}

func getPublicIP() string {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://checkip.amazonaws.com")
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	ip, err := io.ReadAll(resp.Body)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(ip))
}

func getLocalIPFromInterface() string {
	// This would require additional implementation
	// For now, return empty string
	return ""
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

