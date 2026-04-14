package workers

import (
	"context"
	"fmt"
	"sync"

	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/notifications"
)

// MultiWorkerManager manages multiple worker managers for different streams
type MultiWorkerManager struct {
	deps     *deps.Dependencies
	managers map[string]*WorkerManager
	mu       sync.RWMutex
	wg       sync.WaitGroup
}

// NewMultiWorkerManager creates a new multi-worker manager
func NewMultiWorkerManager(deps *deps.Dependencies) *MultiWorkerManager {
	return &MultiWorkerManager{
		deps:     deps,
		managers: make(map[string]*WorkerManager),
	}
}

// RegisterWorkerManager registers a worker manager with a name
func (m *MultiWorkerManager) RegisterWorkerManager(name string, manager *WorkerManager) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.managers[name] = manager
}

// StartAll starts all registered worker managers
func (m *MultiWorkerManager) StartAll(ctx context.Context) error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for name, manager := range m.managers {
		m.wg.Add(1)
		go func(n string, mgr *WorkerManager) {
			defer m.wg.Done()
			if err := mgr.Start(ctx); err != nil {
				m.deps.Logger.PrintError(err, map[string]string{
					"action":  "start_worker_manager",
					"manager": n,
				})
			}
		}(name, manager)

		m.deps.Logger.PrintInfo("Started worker manager", map[string]string{
			"manager": name,
		})
	}

	m.deps.Logger.PrintInfo("All worker managers started", map[string]string{
		"total_managers": fmt.Sprintf("%d", len(m.managers)),
	})

	return nil
}

// StopAll stops all worker managers
func (m *MultiWorkerManager) StopAll() error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var errors []error
	for name, manager := range m.managers {
		if err := manager.Stop(); err != nil {
			errors = append(errors, fmt.Errorf("failed to stop %s worker manager: %w", name, err))
			m.deps.Logger.PrintError(err, map[string]string{
				"action":  "stop_worker_manager",
				"manager": name,
			})
		} else {
			m.deps.Logger.PrintInfo("Stopped worker manager", map[string]string{
				"manager": name,
			})
		}
	}

	// Wait for all worker managers to finish
	m.wg.Wait()

	if len(errors) > 0 {
		return fmt.Errorf("errors stopping worker managers: %v", errors)
	}

	m.deps.Logger.PrintInfo("All worker managers stopped", nil)
	return nil
}

// GetManager returns a specific worker manager by name
func (m *MultiWorkerManager) GetManager(name string) (*WorkerManager, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	manager, exists := m.managers[name]
	return manager, exists
}

// GetManagerNames returns all registered manager names
func (m *MultiWorkerManager) GetManagerNames() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	names := make([]string, 0, len(m.managers))
	for name := range m.managers {
		names = append(names, name)
	}
	return names
}

func NewDefaultMultiWorkerManager(deps *deps.Dependencies) *MultiWorkerManager {
	multiManager := NewMultiWorkerManager(deps)

	postsManager := NewPostsWorkerManager(deps)
	multiManager.RegisterWorkerManager("posts", postsManager)

	commentsManager := NewCommentsWorkerManager(deps)
	multiManager.RegisterWorkerManager("comments", commentsManager)

	if deps.FCMService != nil {
		notificationsManager := NewNotificationsWorkerManager(deps)

		notificationHandler := notifications.NewNotificationHandler(deps)
		notificationsManager.RegisterProcessor(NewNotificationProcessor(deps, notificationHandler))
		multiManager.RegisterWorkerManager("notifications", notificationsManager)
	}

	// Register users worker manager for post count and likes count processing
	usersManager := NewUsersWorkerManager(deps)
	usersManager.RegisterProcessor(NewPostCountProcessor(deps))
	usersManager.RegisterProcessor(NewLikesCountRecalculationProcessor(deps))
	multiManager.RegisterWorkerManager("users", usersManager)

	// Register general worker manager for system jobs like cleanup
	generalManager := NewGeneralWorkerManager(deps)
	generalManager.RegisterProcessor(NewNotificationCleanupProcessor(deps))
	multiManager.RegisterWorkerManager("general", generalManager)

	return multiManager
}
