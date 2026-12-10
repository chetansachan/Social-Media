package events

import (
	"context"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/chetansachan/socialflow/notification-service/internal/models"
	"github.com/redis/go-redis/v9"
)

const dlqTestStream = "social:events"
const dlqTestDLQ = "stream:notifications:dlq"

// fixedHandler returns the configured error for every event, so a test can force
// the permanent-failure and transient-failure paths without a real service.
type fixedHandler struct{ err error }

func (h fixedHandler) HandleEvent(context.Context, models.Event) error { return h.err }

type dlqTestRig struct {
	consumer *Consumer
	client   *redis.Client
	server   *miniredis.Miniredis
}

func newDLQTestRig(t *testing.T, handlerErr error) *dlqTestRig {
	t.Helper()

	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	consumer := NewConsumer(client, fixedHandler{err: handlerErr}, Options{
		Streams:   []string{dlqTestStream},
		Group:     "notification-service",
		Consumer:  "notification-1",
		DLQStream: dlqTestDLQ,
		Logger:    log.New(testWriter{t}, "", 0),
	})
	if err := consumer.ensureGroup(context.Background(), dlqTestStream); err != nil {
		t.Fatalf("ensure group: %v", err)
	}

	return &dlqTestRig{consumer: consumer, client: client, server: server}
}

// deliver appends a well-formed event and hands it to the consumer exactly as
// the read loop would, returning the stream entry ID.
func (r *dlqTestRig) deliver(t *testing.T) string {
	t.Helper()
	ctx := context.Background()

	id, err := r.client.XAdd(ctx, &redis.XAddArgs{
		Stream: dlqTestStream,
		Values: map[string]any{"event": `{"type":"post.liked","event_id":"evt-1","payload":{"post_id":"post-1"}}`},
	}).Result()
	if err != nil {
		t.Fatalf("add event: %v", err)
	}

	read, err := r.client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    "notification-service",
		Consumer: "notification-1",
		Streams:  []string{dlqTestStream, ">"},
		Count:    1,
	}).Result()
	if err != nil {
		t.Fatalf("read group: %v", err)
	}
	if len(read) != 1 || len(read[0].Messages) != 1 {
		t.Fatalf("read = %+v, want one message", read)
	}

	r.consumer.handleMessage(ctx, dlqTestStream, read[0].Messages[0])
	return id
}

func (r *dlqTestRig) pendingCount(t *testing.T) int64 {
	t.Helper()
	pending, err := r.client.XPending(context.Background(), dlqTestStream, "notification-service").Result()
	if err != nil {
		t.Fatalf("xpending: %v", err)
	}
	return pending.Count
}

func (r *dlqTestRig) dlqEntries(t *testing.T) []redis.XMessage {
	t.Helper()
	entries, err := r.client.XRange(context.Background(), dlqTestDLQ, "-", "+").Result()
	if errors.Is(err, redis.Nil) {
		return nil
	}
	// A WRONGTYPE here means the key is the string an unwritable-DLQ test
	// planted, i.e. no dead letters have been stored.
	if err != nil && strings.Contains(err.Error(), "WRONGTYPE") {
		return nil
	}
	if err != nil {
		t.Fatalf("read dlq: %v", err)
	}
	return entries
}

// occupyDLQ makes the DLQ unwritable by holding its key as a string, so XADD
// fails the way it would against a misconfigured key or a read-only replica.
func (r *dlqTestRig) occupyDLQ(t *testing.T) {
	t.Helper()
	if err := r.server.Set(dlqTestDLQ, "not-a-stream"); err != nil {
		t.Fatalf("occupy dlq: %v", err)
	}
}

func TestPermanentFailureIsDeadLetteredThenAcked(t *testing.T) {
	rig := newDLQTestRig(t, models.ErrPermanentEvent)

	rig.deliver(t)

	entries := rig.dlqEntries(t)
	if len(entries) != 1 {
		t.Fatalf("dlq entries = %d, want 1", len(entries))
	}
	if got := entries[0].Values["source_stream"]; got != dlqTestStream {
		t.Errorf("source_stream = %v, want %s", got, dlqTestStream)
	}
	if got := rig.pendingCount(t); got != 0 {
		t.Errorf("pending = %d, want 0 once the DLQ entry is stored", got)
	}
}

// A DLQ write failure must never cost the event. The message stays pending so
// the reclaim loop can retry it; acking it here would delete the only copy.
func TestDeadLetterFailureKeepsMessagePending(t *testing.T) {
	rig := newDLQTestRig(t, models.ErrPermanentEvent)
	rig.occupyDLQ(t)

	rig.deliver(t)

	if got := rig.pendingCount(t); got != 1 {
		t.Fatalf("pending = %d, want 1: the event must survive an unwritable DLQ", got)
	}
	if entries := rig.dlqEntries(t); len(entries) != 0 {
		t.Fatalf("dlq entries = %d, want 0", len(entries))
	}
}

// Once the DLQ recovers the same message must converge: dead-lettered exactly
// once, then acknowledged.
func TestDeadLetterRetryConvergesAfterDLQRecovers(t *testing.T) {
	rig := newDLQTestRig(t, models.ErrPermanentEvent)
	ctx := context.Background()

	rig.occupyDLQ(t)
	rig.deliver(t)
	if got := rig.pendingCount(t); got != 1 {
		t.Fatalf("pending after failed dead-letter = %d, want 1", got)
	}

	// The operator fixes the key; the reclaim loop re-delivers the same entry.
	if !rig.server.Del(dlqTestDLQ) {
		t.Fatalf("release dlq: key did not exist")
	}
	read, err := rig.client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    "notification-service",
		Consumer: "notification-1",
		Streams:  []string{dlqTestStream, "0"},
		Count:    1,
	}).Result()
	if err != nil {
		t.Fatalf("re-read pending: %v", err)
	}
	if len(read) != 1 || len(read[0].Messages) != 1 {
		t.Fatalf("re-delivery = %+v, want the pending message", read)
	}
	rig.consumer.handleMessage(ctx, dlqTestStream, read[0].Messages[0])

	if entries := rig.dlqEntries(t); len(entries) != 1 {
		t.Fatalf("dlq entries = %d, want exactly 1 after recovery", len(entries))
	}
	if got := rig.pendingCount(t); got != 0 {
		t.Fatalf("pending = %d, want 0 after the DLQ accepted the event", got)
	}
}

// A transient failure below the retry budget must stay pending and untouched in
// the DLQ: the message is still eligible for a successful processing attempt.
func TestTransientFailureStaysPendingWithoutDeadLetter(t *testing.T) {
	rig := newDLQTestRig(t, errors.New("downstream unavailable"))

	rig.deliver(t)

	if got := rig.pendingCount(t); got != 1 {
		t.Fatalf("pending = %d, want 1", got)
	}
	if entries := rig.dlqEntries(t); len(entries) != 0 {
		t.Fatalf("dlq entries = %d, want 0 before the budget is exhausted", len(entries))
	}
}
