---- MODULE AtomLattice ----
EXTENDS Integers, FiniteSets
CONSTANTS RingCap, MaxWriteIdx, Workers
VARIABLES writeIdx, flushedIdx, slotEpoch, slotCommitted

Init ==
    /\ writeIdx = 0
    /\ flushedIdx = 0
    /\ slotEpoch = [i \in 0..(RingCap - 1) |-> 0]
    /\ slotCommitted = [i \in 0..(RingCap - 1) |-> FALSE]

ReserveAtom(w) ==
    /\ writeIdx < MaxWriteIdx
    /\ (writeIdx - flushedIdx) < RingCap
    /\ LET slot == writeIdx % RingCap
           epoch == (writeIdx \div RingCap) + 1
       IN /\ slotEpoch' = [slotEpoch EXCEPT ![slot] = epoch]
          /\ slotCommitted' = [slotCommitted EXCEPT ![slot] = FALSE]
          /\ writeIdx' = writeIdx + 1
          /\ UNCHANGED flushedIdx

CommitAtom(idx) ==
    /\ idx < writeIdx
    /\ idx >= flushedIdx
    /\ LET slot == idx % RingCap
       IN /\ slotCommitted[slot] = FALSE
          /\ slotCommitted' = [slotCommitted EXCEPT ![slot] = TRUE]
          /\ UNCHANGED <<writeIdx, flushedIdx, slotEpoch>>

DrainToNVMe ==
    /\ flushedIdx < writeIdx
    /\ LET slot == flushedIdx % RingCap
           expectedEpoch == (flushedIdx \div RingCap) + 1
       IN /\ slotCommitted[slot] = TRUE
          /\ slotEpoch[slot] = expectedEpoch
          /\ flushedIdx' = flushedIdx + 1
          /\ UNCHANGED <<writeIdx, slotEpoch, slotCommitted>>

LatticeSafetyInvariant ==
    /\ flushedIdx <= writeIdx
    /\ (writeIdx - flushedIdx) <= RingCap

Next ==
    \/ \E w \in Workers : ReserveAtom(w)
    \/ \E idx \in 0..(MaxWriteIdx - 1) : CommitAtom(idx)
    \/ DrainToNVMe

Spec == Init /\ [][Next]_<<writeIdx, flushedIdx, slotEpoch, slotCommitted>>
====
