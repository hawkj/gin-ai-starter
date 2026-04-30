package kafka

import (
	"context"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/brick/gin-ai-starter/framework/internal/mq"
)

type Publisher struct {
	writer *kafka.Writer
}

func NewPublisher(brokers []string) *Publisher {
	return &Publisher{
		writer: &kafka.Writer{
			Addr:         kafka.TCP(brokers...),
			RequiredAcks: kafka.RequireAll,
			BatchTimeout: 10 * time.Millisecond,
			Async:        false,
		},
	}
}

func (p *Publisher) Publish(ctx context.Context, msg mq.Message) error {
	headers := make([]kafka.Header, 0, len(msg.Headers))
	for k, v := range msg.Headers {
		headers = append(headers, kafka.Header{Key: k, Value: []byte(v)})
	}

	return p.writer.WriteMessages(ctx, kafka.Message{
		Topic:   msg.Topic,
		Key:     []byte(msg.Key),
		Value:   msg.Body,
		Headers: headers,
	})
}

func (p *Publisher) Close() error {
	return p.writer.Close()
}
