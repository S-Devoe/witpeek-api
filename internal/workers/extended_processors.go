package workers

import (
	"context"
	"fmt"
	"time"

	"github.com/witpeek/internal/deps"
)

type MediaProcessor struct {
	deps *deps.Dependencies
}

// NewMediaProcessor creates a new media processor
func NewMediaProcessor(deps *deps.Dependencies) *MediaProcessor {
	return &MediaProcessor{deps: deps}
}

// JobType returns the job type this processor handles
func (p *MediaProcessor) JobType() JobType {
	return JobTypeImageResize
}

// Info returns processor metadata
func (p *MediaProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategoryMedia,
		Description: "Handles image resizing",
		MaxRetries:  2,
		Timeout:     60 * time.Second,
	}
}

// Process processes media jobs
func (p *MediaProcessor) Process(ctx context.Context, job *Job) error {
	sourcePath, ok := job.Payload["source_path"].(string)
	if !ok {
		return fmt.Errorf("invalid source_path in media job payload")
	}

	targetPath, ok := job.Payload["target_path"].(string)
	if !ok {
		return fmt.Errorf("invalid target_path in media job payload")
	}

	operation, ok := job.Payload["operation"].(string)
	if !ok {
		return fmt.Errorf("invalid operation in media job payload")
	}

	// TODO: Implement actual media processing
	// This could use libraries like imaging, ffmpeg, etc.
	p.deps.Logger.PrintInfo("Media processed", map[string]string{
		"source_path": sourcePath,
		"target_path": targetPath,
		"operation":   operation,
	})

	return nil
}

// AnalyticsProcessor handles analytics jobs
type AnalyticsProcessor struct {
	deps *deps.Dependencies
}

// NewAnalyticsProcessor creates a new analytics processor
func NewAnalyticsProcessor(deps *deps.Dependencies) *AnalyticsProcessor {
	return &AnalyticsProcessor{deps: deps}
}

// JobType returns the job type this processor handles
func (p *AnalyticsProcessor) JobType() JobType {
	return JobTypeUserAnalytics
}

// Info returns processor metadata
func (p *AnalyticsProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategoryAnalytics,
		Description: "Handles user analytics events",
		MaxRetries:  3,
		Timeout:     5 * time.Second,
	}
}

// Process processes analytics jobs
func (p *AnalyticsProcessor) Process(ctx context.Context, job *Job) error {
	event, ok := job.Payload["event"].(string)
	if !ok {
		return fmt.Errorf("invalid event in analytics job payload")
	}

	userID, ok := job.Payload["user_id"].(string)
	if !ok {
		return fmt.Errorf("invalid user_id in analytics job payload")
	}

	// TODO: Implement actual analytics processing
	// This could send to analytics services like Mixpanel, Google Analytics, etc.
	p.deps.Logger.PrintInfo("Analytics event processed", map[string]string{
		"user_id": userID,
		"event":   event,
	})

	return nil
}
