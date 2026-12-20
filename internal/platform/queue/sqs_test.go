package queue_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/google/uuid"

	"github.com/khasherdene-b/relay/internal/platform/queue"
)

// newQueue creates a throwaway queue on the local SQS server (ElasticMQ).
func newQueue(t *testing.T, visibility string) *queue.SQS {
	t.Helper()
	if os.Getenv("AWS_ENDPOINT_URL_SQS") == "" {
		t.Skip("AWS_ENDPOINT_URL_SQS not set: these tests run against a local SQS server")
	}
	ctx := context.Background()
	cfg, err := queue.LoadAWSConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	client := sqs.NewFromConfig(cfg)
	created, err := client.CreateQueue(ctx, &sqs.CreateQueueInput{
		QueueName:  aws.String("relay-test-" + uuid.NewString()[:8]),
		Attributes: map[string]string{"VisibilityTimeout": visibility},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = client.DeleteQueue(ctx, &sqs.DeleteQueueInput{QueueUrl: created.QueueUrl}) })
	q, err := queue.NewSQS(cfg, aws.ToString(created.QueueUrl), 1)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func receiveOne(t *testing.T, q *queue.SQS) queue.Message {
	t.Helper()
	for range 5 {
		msgs, err := q.Receive(context.Background(), 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(msgs) == 1 {
			return msgs[0]
		}
	}
	t.Fatal("no message received")
	return queue.Message{}
}

// The behaviour Relay relies on: an undeleted message comes back with a
// higher receive count and its attributes; a deleted one does not come back.
func TestRedeliveryKeepsAttributes(t *testing.T) {
	q := newQueue(t, "1")
	ctx := context.Background()
	if err := q.Send(ctx, []queue.Outgoing{{Body: "hello", Attributes: map[string]string{"traceparent": "tp"}}}); err != nil {
		t.Fatal(err)
	}
	first := receiveOne(t, q)
	if first.Body != "hello" || first.ReceiveCount != 1 || first.Attributes["traceparent"] != "tp" {
		t.Fatalf("first = %+v", first)
	}
	time.Sleep(1500 * time.Millisecond) // visibility timeout expires, no delete
	second := receiveOne(t, q)
	if second.ReceiveCount != 2 || second.Attributes["traceparent"] != "tp" {
		t.Fatalf("redelivery = %+v", second)
	}
	if err := q.Delete(ctx, second.ReceiptHandle); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if msgs, _ := q.Receive(ctx, 10); len(msgs) != 0 {
		t.Fatalf("deleted message came back: %+v", msgs)
	}
}

func TestExtendVisibilityHoldsTheMessage(t *testing.T) {
	q := newQueue(t, "1")
	ctx := context.Background()
	_ = q.Send(ctx, []queue.Outgoing{{Body: "slow"}})
	m := receiveOne(t, q)
	if err := q.ExtendVisibility(ctx, m.ReceiptHandle, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond) // past the original 1s timeout
	if msgs, _ := q.Receive(ctx, 1); len(msgs) != 0 {
		t.Fatal("message reappeared despite the extension")
	}
	d, err := q.Depth(ctx)
	if err != nil || d.InFlight != 1 || d.Visible != 0 {
		t.Fatalf("depth = %+v, %v", d, err)
	}
}

func TestSendBatchesOverTen(t *testing.T) {
	q := newQueue(t, "30")
	ctx := context.Background()
	msgs := make([]queue.Outgoing, 23)
	for i := range msgs {
		msgs[i] = queue.Outgoing{Body: uuid.NewString()}
	}
	if err := q.Send(ctx, msgs); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for range 10 {
		got, _ := q.Receive(ctx, 10)
		seen += len(got)
		if seen == len(msgs) {
			break
		}
	}
	if seen != len(msgs) {
		t.Fatalf("received %d of %d", seen, len(msgs))
	}
}
