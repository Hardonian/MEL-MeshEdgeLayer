# MEL contribution brief for mesh

MEL can help make mesh’s v0 design verifiable. Its existing ingest, replay, and diagnostics code provides examples of how to distinguish local observations, incomplete history, and claims from external test producers. The reviewed mesh revision contains the threat model, wire-format skeleton, and Rust ADR. Its protocol harness and diagnostic contract are still open work. [Reviewed mesh revision](https://github.com/codehubbers/mesh/tree/3051948e8f87b49bcf9251c4eb95bb5bdf4c05fa)

| Topic | What MEL can supply now | What is needed upstream |
| --- | --- | --- |
| Goals and scope | Direct and relayed file scenarios with independent discovery, reachability, authentication, delivery, and integrity outcomes. | Agree on the v0 acceptance criteria and execute the scenarios against a reference build. [Goals and scope](https://github.com/codehubbers/mesh/discussions/2) · [Goals document](https://github.com/codehubbers/mesh/discussions/16) |
| Prior art and transports | A live Yggdrasil diagnostics example and a Meshtastic TCP fixture that records interruption, reconnect, persistence, and duplicate suppression. | Define the observations shared across supported mesh transports and which observations depend on the path. [Prior art](https://github.com/codehubbers/mesh/discussions/3) · [Transport](https://github.com/codehubbers/mesh/discussions/5) |
| Threat model, versions, and metadata | A report format with explicit unknowns and a local diagnostic which exposes counts while omitting peer keys and endpoints. | Define observer-visible metadata, version rejection, and the distinct effects of authenticated peer identity and message delivery. [Threat model](https://github.com/codehubbers/mesh/discussions/4) · [Versions](https://github.com/codehubbers/mesh/discussions/13) · [Metadata](https://github.com/codehubbers/mesh/discussions/14) |
| Identity and discovery | Separate test outcomes for learning a candidate, reaching it, and authenticating its expected identity. | Turn the settled rotation and bootstrap discussions into trace expectations, including interrupted or stale state. The GitHub threads are closed. [Key lifecycle](https://github.com/codehubbers/mesh/discussions/7) · [Bootstrap](https://github.com/codehubbers/mesh/discussions/9) |
| Naming | A test-report structure that can hold observations from independent implementations. | Specify record ordering, expiration, and revocation before assigning expected outcomes to stale-cache tests. [Naming](https://github.com/codehubbers/mesh/discussions/8) |
| Reliability | A proposed loss-and-rekey event trace and an example of how MEL preserves visibility into incomplete replay. | Define the ACK boundary, retry semantics across rekey, and what result the sender exposes when delivery is uncertain. [Reliability](https://github.com/codehubbers/mesh/discussions/15) |

The [cases](cases.json) and [report schema](protocol-test-report.schema.json) are available for upstream review. The [Rust consumer tests](../../../tools/mesh-conformance-rust) validate the shared report fixtures. A first live mesh adapter needs an agreed local diagnostic surface and fixtures from the reference daemon. MEL can provide two examples of bounded status collection, Yggdrasil peer counts and Reticulum interface counts with sample expiration. [Current protocol support](../../ops/support-matrix.md)

## Draft replies

### Goals document (#16)

> Thanks for putting concrete acceptance criteria in the draft. I’d like to turn the file exchange into two repeatable cases, one direct and one with direct reachability disabled and a test relay available. In both I’d record name resolution, expected peer authentication, and receipt of the complete file as separate outcomes. I’ve put the initial cases in MEL, including a known file digest. The two-new-operators exercise can then tell us where the docs and setup need work under real conditions.

### Transport (#5)

> From working on MEL’s transport diagnostics, I’d like to agree early on what the caller can observe when a path breaks and comes back. Our TCP replay fixture records reconnect, persistence, and duplicate suppression separately. For mesh I’d start with an independent result for reachability, peer authentication, and application delivery, with an explicit unknown result when the implementation can’t observe one of those. Would that fit the proposed transport interface without making v0 commit to a fallback?

### Naming (#8)

> I’d like to write a small expiry and revocation test once the record rules settle. One case would cache a valid address record, observe a later revocation, restart the resolver, and then present the older signed record again. What state needs to survive the restart for independent implementations to agree? A separate case could cover an expired cache when the resolver cannot refresh it. Keeping both cases tied to a synthetic identity would also let us share the results without exposing anyone’s local petnames.

### Metadata (#14)

> I agree that the matrix should say what each observer sees. I’d add one row for the DHT node receiving a name lookup, including what it can infer about repeated interest and where caching changes that. MEL’s Yggdrasil check deliberately exposes peer counts and a timestamp, so it gives us one example of what a useful local diagnostic can report with a small disclosure surface. I’d like mesh to make that diagnostic boundary explicit too.

### Reliability (#15)

> I’ve put the loss-and-rekey case into an event trace we can use from Rust or Go. The receiver accepts a unit, its ACK is lost, and the sender reaches a rekey boundary before retrying. I’d like to assert both the sender’s completion state and how many times the receiving application saw the unit. What does the ACK promise in v0, and which state do we expect to survive rekey? Once those are settled I can fill in the expected results in the fixture.
