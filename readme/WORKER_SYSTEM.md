# Generic Worker System Documentation

## Overview

The worker system is designed to handle all types of background jobs in the application, not just posts. It supports notifications, media processing, analytics, and any other asynchronous tasks.

## Architecture

### Core Components

1. **Job Types** - Categorized by functionality:

   - Posts: `JobTypePostLike`, `JobTypePostView`, `JobTypePostComment`
   - Notifications: `JobTypeNotificationPush`, `JobTypeNotificationEmail`, `JobTypeNotificationSMS`
   - Media: `JobTypeImageResize`, `JobTypeVideoTranscode`
   - Analytics: `JobTypeUserAnalytics`, `JobTypeMetrics`
   - System: `JobTypeBatch`, `JobTypeCleanup`, `JobTypeBackup`

2. **Priority System** - Jobs can have priorities:

   - `PriorityUrgent` (10) - Critical system alerts
   - `PriorityCritical` (9) - Security notifications
   - `PriorityHigh` (5) - User notifications
   - `PriorityNormal` (3) - Regular operations
   - `PriorityLow` (1) - Cleanup tasks

3. **Processor Categories** - Logical groupings:
   - `CategoryPosts` - Post-related operations
   - `CategoryNotifications` - All notification types
   - `CategoryMedia` - Image/video processing
   - `CategoryAnalytics` - Event tracking
   - `CategorySystem` - Maintenance tasks

## Adding New Job Types

### 1. Define Job Type

```go
// In types.go
const (
    JobTypeNewFeature JobType = "new_feature"
)
```

### 2. Create Processor

```go
// In new_processor.go
type NewFeatureProcessor struct {
    deps *deps.Dependencies
}

func (p *NewFeatureProcessor) JobType() JobType {
    return JobTypeNewFeature
}

func (p *NewFeatureProcessor) Info() ProcessorInfo {
    return ProcessorInfo{
        Category:    CategorySystem,
        Description: "Handles new feature processing",
        MaxRetries:  3,
        Timeout:     30 * time.Second,
    }
}

func (p *NewFeatureProcessor) Process(ctx context.Context, job *Job) error {
    // Implementation here
    return nil
}
```

### 3. Register Processor

```go
// In manager.go NewWorkerManager function
wm.RegisterProcessor(NewNewFeatureProcessor(deps))
```

## Job Enqueueing Examples

### High Priority Notification

```go
job := &Job{
    Type:     JobTypeNotificationPush,
    Priority: PriorityHigh,
    Payload: map[string]interface{}{
        "recipient_id": userID,
        "title":       "New Message",
        "message":     "You have a new message!",
    },
}
workerManager.EnqueueJob(job.Type, job.Payload)
```

### Delayed Email

```go
job := &Job{
    Type:      JobTypeNotificationEmail,
    Priority:  PriorityNormal,
    ProcessAt: time.Now().Add(5 * time.Minute),
    Payload: map[string]interface{}{
        "email":   "user@example.com",
        "subject": "Weekly Summary",
        "body":    emailBody,
    },
}
```

### Batch Operations

```go
job := &Job{
    Type:     JobTypeBatch,
    Priority: PriorityLow,
    Payload: map[string]interface{}{
        "operations": []BatchOperation{
            {
                JobType:  JobTypePostLike,
                EntityID: "post123",
                UserID:   "user456",
                Action:   "like",
                Delta:    1,
            },
        },
    },
}
```

## Redis Stream Integration

Jobs are automatically processed from Redis streams:

1. Handlers execute Redis Lua scripts
2. Scripts add events to `app:events` stream
3. Workers consume from stream using consumer group `app-workers`
4. Events are converted to jobs and processed

## Configuration

### Development

```go
config := &Config{
    WorkerCount:           4,
    QueueSize:            1000,
    RedisStreamName:      "app:events:dev",
    HighPriorityThreshold: 5,
}
```

### Production

```go
config := &Config{
    WorkerCount:           16,
    QueueSize:            5000,
    RedisStreamName:      "app:events:prod",
    HighPriorityThreshold: 7,
    JobTimeout:           60 * time.Second,
}
```

## Monitoring

### Job Metrics

- Jobs processed per second
- Average processing time
- Error rates by job type
- Queue depth

### Worker Health

- Active workers
- Worker utilization
- Failed job retry counts
- Dead letter queue size

## Error Handling

### Retries

Jobs automatically retry with exponential backoff:

1. First retry: 1 second delay
2. Second retry: 2 seconds delay
3. Third retry: 4 seconds delay

### Dead Letter Queue

Jobs that exceed max retries are moved to a dead letter queue for manual review.

## Best Practices

### Job Design

1. **Idempotent**: Jobs should be safe to run multiple times
2. **Small Payloads**: Keep job data minimal
3. **Timeout Aware**: Respect context cancellation
4. **Error Logging**: Log detailed error information

### Performance

1. **Batch Related Operations**: Group similar jobs together
2. **Use Appropriate Priorities**: Don't make everything high priority
3. **Monitor Queue Depth**: Scale workers based on load
4. **Database Connections**: Use connection pooling efficiently

### Reliability

1. **Graceful Degradation**: Handle processor failures gracefully
2. **Circuit Breaker**: Stop processing failing job types temporarily
3. **Health Checks**: Monitor worker and Redis health
4. **Backup Strategies**: Persist critical jobs to disk

This generic worker system provides the foundation for handling all background processing needs as the application grows.
