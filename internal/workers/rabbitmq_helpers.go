package workers

import (
	"context"
	"log"
	"time"

	"github.com/witpeek/infra/rabbitmq"
)

// PublishToQueue is a helper function to publish a job to a RabbitMQ queue
func PublishToQueue(ctx context.Context, client *rabbitmq.RabbitMQClient, queueName string, job *Job) error {
	if client == nil {
		return nil // Silently skip if no client
	}

	data := make(map[string]interface{})
	data["id"] = job.ID
	data["type"] = string(job.Type)
	for k, v := range job.Payload {
		data[k] = v
	}
	data["timestamp"] = time.Now().UnixMilli()

	return client.PublishRaw(ctx, queueName, data)
}

// BatchPublishToQueue publishes multiple jobs to a queue
func BatchPublishToQueue(ctx context.Context, client *rabbitmq.RabbitMQClient, queueName string, jobs []*Job) error {
	if client == nil {
		return nil // Silently skip if no client
	}

	for _, job := range jobs {
		if err := PublishToQueue(ctx, client, queueName, job); err != nil {
			log.Printf("Failed to publish job %s: %v", job.ID, err)
			// Continue with other jobs
		}
	}

	return nil
}
