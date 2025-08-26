package ws

import (
	"context"
	"log"
	"runtime"
	"sync"
	"time"

	"github.com/oklog/ulid"
)

// ConnectionLimits defines connection and memory limits for scalability
type ConnectionLimits struct {
	MaxTotalConnections   int   // Maximum total connections across all users
	MaxConnectionsPerUser int   // Maximum connections per individual user
	MaxMemoryUsage        int64 // Maximum memory usage in bytes
	ConnectionTimeout     time.Duration
	IdleTimeout           time.Duration
}

// DefaultConnectionLimits returns optimized limits for 100K users
func DefaultConnectionLimits() ConnectionLimits {
	return ConnectionLimits{
		MaxTotalConnections:   100000,                 // 100K total connections
		MaxConnectionsPerUser: 5,                      // Max 5 devices per user
		MaxMemoryUsage:        2 * 1024 * 1024 * 1024, // 2GB max memory
		ConnectionTimeout:     5 * time.Minute,        // 5 minute connection timeout
		IdleTimeout:           30 * time.Minute,       // 30 minute idle timeout
	}
}

// ConnectionManager manages connection limits and cleanup
type ConnectionManager struct {
	limits           ConnectionLimits
	totalConnections int
	userConnections  map[ulid.ULID]int
	mu               sync.RWMutex
	ctx              context.Context
	cancel           context.CancelFunc
}

// NewConnectionManager creates a new connection manager with limits
func NewConnectionManager(limits ConnectionLimits) *ConnectionManager {
	ctx, cancel := context.WithCancel(context.Background())
	cm := &ConnectionManager{
		limits:          limits,
		userConnections: make(map[ulid.ULID]int),
		ctx:             ctx,
		cancel:          cancel,
	}

	// Start memory monitoring
	go cm.monitorMemoryUsage()

	return cm
}

// CanAcceptConnection checks if a new connection can be accepted
func (cm *ConnectionManager) CanAcceptConnection(userID ulid.ULID) bool {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	// Check total connection limit
	if cm.totalConnections >= cm.limits.MaxTotalConnections {
		log.Printf("Connection rejected: total connection limit reached (%d)", cm.limits.MaxTotalConnections)
		return false
	}

	// Check per-user connection limit
	if cm.userConnections[userID] >= cm.limits.MaxConnectionsPerUser {
		log.Printf("Connection rejected: user %s has too many connections (%d)", userID, cm.userConnections[userID])
		return false
	}

	return true
}

// AddConnection records a new connection
func (cm *ConnectionManager) AddConnection(userID ulid.ULID) {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	cm.totalConnections++
	cm.userConnections[userID]++
}

// RemoveConnection records connection removal
func (cm *ConnectionManager) RemoveConnection(userID ulid.ULID) {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if cm.totalConnections > 0 {
		cm.totalConnections--
	}

	if cm.userConnections[userID] > 0 {
		cm.userConnections[userID]--
		if cm.userConnections[userID] == 0 {
			delete(cm.userConnections, userID)
		}
	}
}

// GetConnectionStats returns current connection statistics
func (cm *ConnectionManager) GetConnectionStats() (int, int) {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	return cm.totalConnections, len(cm.userConnections)
}

// monitorMemoryUsage monitors memory usage and triggers cleanup if needed
func (cm *ConnectionManager) monitorMemoryUsage() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-cm.ctx.Done():
			return
		case <-ticker.C:
			var m runtime.MemStats
			runtime.GC() // Force garbage collection
			runtime.ReadMemStats(&m)

			currentMemory := int64(m.Alloc)
			if currentMemory > cm.limits.MaxMemoryUsage {
				log.Printf("WARNING: Memory usage (%d MB) exceeds limit (%d MB)",
					currentMemory/(1024*1024), cm.limits.MaxMemoryUsage/(1024*1024))

				// Force garbage collection
				runtime.GC()
				runtime.ReadMemStats(&m)
				log.Printf("After GC: Memory usage: %d MB", m.Alloc/(1024*1024))
			}
		}
	}
}

// Stop stops the connection manager
func (cm *ConnectionManager) Stop() {
	cm.cancel()
}
