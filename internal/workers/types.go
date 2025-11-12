package workers

import (
	"context"
	"time"

	redisx "github.com/witpeek/infra/redis"
	"github.com/witpeek/internal/deps"
)

// Priority levels for jobs
const (
	PriorityLow      = 1
	PriorityNormal   = 3
	PriorityHigh     = 5
	PriorityCritical = 9
	PriorityUrgent   = 10
)

// JobType represents different types of background jobs
type JobType string

const (
	// Posts related jobs
	JobTypePostLike   JobType = "post_like"
	JobTypePostUnlike JobType = "post_unlike"
	JobTypePostView   JobType = "post_view"
	// JobTypePostComment  JobType = "post_comment"
	JobTypePostReaction JobType = "post_reaction"

	// Comments related jobs
	JobTypeCreateComment   JobType = "comment_create"
	JobTypeCommentReaction JobType = "comment_reaction"
	JobTypeCommentLike     JobType = "comment_like"
	JobTypeCommentUnlike   JobType = "comment_unlike"

	// Notification jobs
	JobTypeNotificationPush  JobType = "notification_push"
	JobTypeNotificationEmail JobType = "notification_email"
	JobTypeNotificationSMS   JobType = "notification_sms"

	// Live stream jobs
	JobTypeLiveStreamNotification JobType = "livestream_notification"

	// User related jobs
	JobTypeUserUpdate    JobType = "user_update"
	JobTypeUserAnalytics JobType = "user_analytics"

	// System jobs
	JobTypeBatch               JobType = "batch"
	JobTypeCleanup             JobType = "cleanup"
	JobTypeNotificationCleanup JobType = "notification_cleanup"
	JobTypeMetrics             JobType = "metrics"
	JobTypeBackup              JobType = "backup"

	// Media processing
	JobTypeImageResize    JobType = "image_resize"
	JobTypeVideoTranscode JobType = "video_transcode"

	// Social features
	JobTypeFollow   JobType = "follow"
	JobTypeUnfollow JobType = "unfollow"
)

// Job represents a background job to be processed
type Job struct {
	ID         string                 `json:"id"`
	Type       JobType                `json:"type"`
	Payload    map[string]interface{} `json:"payload"`
	Priority   int                    `json:"priority"` // Higher number = higher priority
	Retries    int                    `json:"retries"`
	MaxRetries int                    `json:"max_retries"`
	CreatedAt  time.Time              `json:"created_at"`
	ProcessAt  time.Time              `json:"process_at"` // For delayed jobs
	ExpiresAt  *time.Time             `json:"expires_at"` // Optional expiration
}

// Worker represents a background worker
type Worker interface {
	Start(ctx context.Context) error
	Stop() error
	ID() string
}

// JobProcessor processes specific job types
type JobProcessor interface {
	Process(ctx context.Context, job *Job) error
	JobType() JobType
}

// BatchOperation represents a batch operation for efficient DB writes
type BatchOperation struct {
	JobType   JobType                `json:"job_type"`  // Type of operation
	EntityID  string                 `json:"entity_id"` // Post ID, User ID, etc.
	UserID    string                 `json:"user_id"`
	Action    string                 `json:"action"` // "like", "unlike", "view", "follow", etc.
	Delta     int                    `json:"delta"`  // +1 or -1 for counters
	Data      map[string]interface{} `json:"data"`   // Additional data
	Timestamp time.Time              `json:"timestamp"`
}

// WorkerPool manages multiple workers
type WorkerPool struct {
	workers     []Worker
	processors  map[JobType]JobProcessor
	jobQueue    chan *Job
	quit        chan bool
	workerCount int
}

// Config holds worker configuration
type Config struct {
	WorkerCount  int           `json:"worker_count"`
	QueueSize    int           `json:"queue_size"`
	BatchSize    int           `json:"batch_size"`
	BatchTimeout time.Duration `json:"batch_timeout"`
	RetryDelay   time.Duration `json:"retry_delay"`
	MaxRetries   int           `json:"max_retries"`

	// Redis stream configuration
	RedisStreamName string `json:"redis_stream_name"`
	ConsumerGroup   string `json:"consumer_group"`
	ConsumerName    string `json:"consumer_name"`

	// Job processing configuration
	HighPriorityThreshold int           `json:"high_priority_threshold"` // Jobs with priority >= this get processed first
	JobTimeout            time.Duration `json:"job_timeout"`             // Max time per job
	CleanupInterval       time.Duration `json:"cleanup_interval"`        // How often to clean expired jobs
}

// DefaultConfig returns sensible defaults for posts worker
func DefaultConfig() *Config {
	return &Config{
		WorkerCount:           10,   // Increased for handling multiple job types
		QueueSize:             2000, // Larger queue for mixed workload
		BatchSize:             100,
		BatchTimeout:          5 * time.Second,
		RetryDelay:            time.Second,
		MaxRetries:            3,
		RedisStreamName:       redisx.StreamNamePosts,    // Use posts stream
		ConsumerGroup:         redisx.ConsumerGroupPosts, // Use posts consumer group
		ConsumerName:          redisx.ConsumerNamePosts,  // Use posts consumer name
		HighPriorityThreshold: 5,                         // Priority >= 5 gets processed first
		JobTimeout:            30 * time.Second,
		CleanupInterval:       5 * time.Minute,
	}
}

// PostsWorkerConfig returns configuration for posts worker
func PostsWorkerConfig() *Config {
	return DefaultConfig() // Posts is the default
}

// CommentsWorkerConfig returns configuration for comments worker
func CommentsWorkerConfig() *Config {
	config := DefaultConfig()
	config.RedisStreamName = redisx.StreamNameComments
	config.ConsumerGroup = redisx.ConsumerGroupComments
	config.ConsumerName = redisx.ConsumerNameComments
	return config
}

// UsersWorkerConfig returns configuration for users worker
func UsersWorkerConfig() *Config {
	config := DefaultConfig()
	config.RedisStreamName = redisx.StreamNameUsers
	config.ConsumerGroup = redisx.ConsumerGroupUsers
	config.ConsumerName = redisx.ConsumerNameUsers
	return config
}

// GeneralWorkerConfig returns configuration for general worker
func GeneralWorkerConfig() *Config {
	config := DefaultConfig()
	config.RedisStreamName = redisx.StreamNameGeneral
	config.ConsumerGroup = redisx.ConsumerGroupGeneral
	config.ConsumerName = redisx.ConsumerNameGeneral
	return config
}

// NotificationsWorkerConfig returns configuration for notifications worker
func NotificationsWorkerConfig() *Config {
	config := DefaultConfig()
	config.RedisStreamName = redisx.StreamNameNotifications
	config.ConsumerGroup = redisx.ConsumerGroupNotifications
	config.ConsumerName = redisx.ConsumerNameNotifications
	config.BatchSize = 50   // Higher throughput for notifications
	config.WorkerCount = 4  // More workers for parallel processing
	config.QueueSize = 1000 // Larger queue for notification bursts
	return config
}

// NotificationJob represents notification-specific job data
type NotificationJob struct {
	RecipientID   string                 `json:"recipient_id"`
	Type          string                 `json:"type"` // "push", "email", "sms"
	Title         string                 `json:"title"`
	Message       string                 `json:"message"`
	Data          map[string]interface{} `json:"data"`
	ScheduledTime *time.Time             `json:"scheduled_time,omitempty"`
}

// MediaJob represents media processing job data
type MediaJob struct {
	FileID     string                 `json:"file_id"`
	SourcePath string                 `json:"source_path"`
	TargetPath string                 `json:"target_path"`
	Operation  string                 `json:"operation"` // "resize", "transcode", "compress"
	Parameters map[string]interface{} `json:"parameters"`
	Quality    string                 `json:"quality,omitempty"`
}

// AnalyticsJob represents analytics processing job data
type AnalyticsJob struct {
	UserID     string                 `json:"user_id,omitempty"`
	Event      string                 `json:"event"`
	Properties map[string]interface{} `json:"properties"`
	Timestamp  time.Time              `json:"timestamp"`
}

// ProcessorCategory groups related processors
type ProcessorCategory string

const (
	CategoryPosts         ProcessorCategory = "posts"
	CategoryNotifications ProcessorCategory = "notifications"
	CategoryUsers         ProcessorCategory = "users"
	CategoryMedia         ProcessorCategory = "media"
	CategoryAnalytics     ProcessorCategory = "analytics"
	CategorySystem        ProcessorCategory = "system"
)

// ProcessorInfo provides metadata about a processor
type ProcessorInfo struct {
	Category    ProcessorCategory `json:"category"`
	Description string            `json:"description"`
	MaxRetries  int               `json:"max_retries"`
	Timeout     time.Duration     `json:"timeout"`
}

// ExtendedJobProcessor adds metadata to job processors
type ExtendedJobProcessor interface {
	JobProcessor
	Info() ProcessorInfo
}

// Helper functions for creating entity-specific worker managers

// NewPostsWorkerManager creates a worker manager for posts events
func NewPostsWorkerManager(dependencies *deps.Dependencies) *WorkerManager {
	return NewWorkerManager(dependencies, PostsWorkerConfig())
}

// NewCommentsWorkerManager creates a worker manager for comments events
func NewCommentsWorkerManager(dependencies *deps.Dependencies) *WorkerManager {
	return NewWorkerManager(dependencies, CommentsWorkerConfig())
}

// NewUsersWorkerManager creates a worker manager for users events
func NewUsersWorkerManager(dependencies *deps.Dependencies) *WorkerManager {
	return NewWorkerManager(dependencies, UsersWorkerConfig())
}

// NewGeneralWorkerManager creates a worker manager for general events
func NewGeneralWorkerManager(dependencies *deps.Dependencies) *WorkerManager {
	return NewWorkerManager(dependencies, GeneralWorkerConfig())
}

// NewNotificationsWorkerManager creates a worker manager for notification events
func NewNotificationsWorkerManager(dependencies *deps.Dependencies) *WorkerManager {
	return NewWorkerManager(dependencies, NotificationsWorkerConfig())
}
