package queue

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"go.opentelemetry.io/contrib/instrumentation/github.com/aws/aws-sdk-go-v2/otelaws"
)

// LoadAWSConfig reads the standard AWS configuration chain. Locally,
// AWS_ENDPOINT_URL_SQS points it at ElasticMQ; unset, the same code reaches
// real SQS with a profile, SSO or IAM role. Calls are traced.
func LoadAWSConfig(ctx context.Context) (aws.Config, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return aws.Config{}, fmt.Errorf("queue: load aws config: %w", err)
	}
	otelaws.AppendMiddlewares(&cfg.APIOptions)
	return cfg, nil
}

// SQS is a Queue backed by Amazon SQS or anything that speaks its API.
type SQS struct {
	client   *sqs.Client
	url      string
	waitSecs int32
}

var _ Queue = (*SQS)(nil)

func NewSQS(cfg aws.Config, queueURL string, waitSecs int32) (*SQS, error) {
	if queueURL == "" {
		return nil, errors.New("queue: queue URL is required")
	}
	return &SQS{client: sqs.NewFromConfig(cfg), url: queueURL, waitSecs: waitSecs}, nil
}

// Send uses SendMessageBatch, ten messages per call (the SQS limit).
func (q *SQS) Send(ctx context.Context, msgs []Outgoing) error {
	for start := 0; start < len(msgs); start += 10 {
		end := min(start+10, len(msgs))
		entries := make([]types.SendMessageBatchRequestEntry, 0, end-start)
		for i, m := range msgs[start:end] {
			entries = append(entries, types.SendMessageBatchRequestEntry{
				Id:                aws.String(strconv.Itoa(i)),
				MessageBody:       aws.String(m.Body),
				MessageAttributes: toAttributes(m.Attributes),
			})
		}
		out, err := q.client.SendMessageBatch(ctx, &sqs.SendMessageBatchInput{
			QueueUrl: aws.String(q.url), Entries: entries,
		})
		if err != nil {
			return fmt.Errorf("queue: send batch: %w", err)
		}
		if len(out.Failed) > 0 {
			return fmt.Errorf("queue: %d of %d messages failed, first: %s",
				len(out.Failed), len(entries), aws.ToString(out.Failed[0].Message))
		}
	}
	return nil
}

func (q *SQS) Receive(ctx context.Context, n int) ([]Message, error) {
	out, err := q.client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:                    aws.String(q.url),
		MaxNumberOfMessages:         int32(min(max(n, 1), 10)), //nolint:gosec // clamped to 1-10
		WaitTimeSeconds:             q.waitSecs,
		MessageAttributeNames:       []string{"All"},
		MessageSystemAttributeNames: []types.MessageSystemAttributeName{types.MessageSystemAttributeNameApproximateReceiveCount},
	})
	if err != nil {
		return nil, fmt.Errorf("queue: receive: %w", err)
	}
	msgs := make([]Message, 0, len(out.Messages))
	for _, m := range out.Messages {
		count, _ := strconv.Atoi(m.Attributes[string(types.MessageSystemAttributeNameApproximateReceiveCount)])
		attrs := make(map[string]string, len(m.MessageAttributes))
		for k, v := range m.MessageAttributes {
			attrs[k] = aws.ToString(v.StringValue)
		}
		msgs = append(msgs, Message{
			Body: aws.ToString(m.Body), Attributes: attrs,
			ReceiptHandle: aws.ToString(m.ReceiptHandle), ReceiveCount: count,
		})
	}
	return msgs, nil
}

func (q *SQS) Delete(ctx context.Context, receiptHandle string) error {
	if _, err := q.client.DeleteMessage(ctx, &sqs.DeleteMessageInput{
		QueueUrl: aws.String(q.url), ReceiptHandle: aws.String(receiptHandle),
	}); err != nil {
		return fmt.Errorf("queue: delete: %w", err)
	}
	return nil
}

func (q *SQS) ExtendVisibility(ctx context.Context, receiptHandle string, d time.Duration) error {
	if _, err := q.client.ChangeMessageVisibility(ctx, &sqs.ChangeMessageVisibilityInput{
		QueueUrl: aws.String(q.url), ReceiptHandle: aws.String(receiptHandle),
		VisibilityTimeout: int32(d.Seconds()),
	}); err != nil {
		return fmt.Errorf("queue: extend visibility: %w", err)
	}
	return nil
}

func (q *SQS) Depth(ctx context.Context) (Depth, error) {
	out, err := q.client.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl: aws.String(q.url),
		AttributeNames: []types.QueueAttributeName{
			types.QueueAttributeNameApproximateNumberOfMessages,
			types.QueueAttributeNameApproximateNumberOfMessagesNotVisible,
		},
	})
	if err != nil {
		return Depth{}, fmt.Errorf("queue: depth: %w", err)
	}
	visible, _ := strconv.Atoi(out.Attributes[string(types.QueueAttributeNameApproximateNumberOfMessages)])
	inFlight, _ := strconv.Atoi(out.Attributes[string(types.QueueAttributeNameApproximateNumberOfMessagesNotVisible)])
	return Depth{Visible: visible, InFlight: inFlight}, nil
}

func toAttributes(in map[string]string) map[string]types.MessageAttributeValue {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]types.MessageAttributeValue, len(in))
	for k, v := range in {
		if v != "" {
			out[k] = types.MessageAttributeValue{DataType: aws.String("String"), StringValue: aws.String(v)}
		}
	}
	return out
}
