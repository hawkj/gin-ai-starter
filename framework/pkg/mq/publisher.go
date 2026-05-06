package mq

import "context"

// Message is the domain-level event envelope used by producers.
type Message struct {
	Topic   string
	Key     string
	Body    []byte
	Headers map[string]string
}

// Publisher abstracts the message bus implementation (Kafka, RocketMQ, etc.).
type Publisher interface {
	Publish(ctx context.Context, msg Message) error
	Close() error
}
