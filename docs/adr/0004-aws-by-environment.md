# 4. Choose local or real AWS through the environment only

**Status:** accepted

## Context

Relay targets Amazon SQS but must run and be tested without an AWS account.

## Decision

The code uses the AWS SDK's default configuration chain and nothing else.
Locally, `AWS_ENDPOINT_URL_SQS` points the SDK at ElasticMQ, an
SQS-compatible server. In AWS, that variable is unset and credentials come
from a profile, SSO or an IAM role. There is no "local mode" flag in the code.

`deploy/aws/sqs.yaml` defines the queues, the dead-letter queue, the redrive
policy and least-privilege managed policies for the API, the worker and
operators.

## Consequences

- The same binary runs locally, in CI and in AWS.
- ElasticMQ is not SQS. Tests cover the behaviour Relay depends on
  (redelivery with a higher receive count, attributes, visibility changes,
  batching), but limits, latency and IAM are only exercised in a real
  account.
