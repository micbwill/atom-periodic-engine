// Package consensus implements a 3-node Flexible Paxos quorum cluster with
// piggybacked commit watermarks, automated leader failover, and O(1) replica
// catch-up streaming from the leader's C11 mmap ring.
package consensus
