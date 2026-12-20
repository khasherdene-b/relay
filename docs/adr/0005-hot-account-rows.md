# 5. Keep one running-total row per account

**Status:** accepted, with a known limit

## Context

The protected effect is a running total per account. Two common designs:
update one row per account, or append entries and sum them on read.

## Decision

`account_totals` has one row per account, updated in the ledger transaction.
Reads are a primary-key lookup.

## Consequences

- Simple, and reads are O(1).
- Every job for the same account updates the same row, so those transactions
  serialise on its lock. Throughput for a single very busy account is bounded
  by one transaction at a time; different accounts do not contend. The load
  test deliberately puts all jobs on one account, which is the worst case.
- If one account ever dominates traffic, the next step is to append to an
  entries table and maintain the total asynchronously, or to shard the total
  into N rows summed on read.
