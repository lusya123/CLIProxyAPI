# Antigravity App 2.39.0 connection lifecycle observations

On 2026-12-11, a local macOS arm64 observation compared the official Antigravity App 2.39.0 (runtime CL 1038497264) with this branch. The reference remains the App's observed `antigravity/hub` identity, not the CLI. This experiment establishes a bounded connection-lifecycle difference; it does not establish complete client parity or explain an account suspension.

## Method and boundaries

Process/socket metadata was sampled 500 times over approximately 16 minutes 42 seconds, including baseline, observation, and restoration. A separate HTTP observation phase lasted approximately 11 minutes 19 seconds and recorded 66 App requests and five CPA requests across the selected Google hosts. The App completed two short conversation turns. CPA replayed the previously controlled full App input through its native Gemini endpoint.

The HTTP observer used process-scoped trust and forwarded through the workstation's existing HTTP proxy. It preserved streaming responses and recorded timestamps, paths, status codes, sizes, and connection relationships. No system CA or global proxy setting was changed. Credentials, full prompts, and raw bodies are not published.

Because the observer terminates TLS, its downstream connection observations are not proof of native TLS equivalence. The native metadata phase independently showed connections surviving across requests and many approximately 90-second socket lifetimes. Native packet capture was unavailable, so DNS packets, TCP keepalive probes, retransmission, and TLS resumption remain unverified.

## Connection reuse

The App reused one upstream HTTP connection for two main-model inference calls and several background calls. After the final response on that connection, it closed approximately 90.002 seconds later. Its separate Flash Lite connection closed after 90.004 seconds. Sixteen App connections had observed idle-close delays between 90.002 and 90.031 seconds.

The original local CPA configuration selected short-lived connection mode. Its observed inference connection closed approximately 0.001 seconds after the response ended. Enabling existing pool settings allowed a model-catalog request and two inference requests to share one connection; it closed 90.003 seconds after its final response. Both inferences returned HTTP 200 and `OK`.

The tested local profile was:

```yaml
oauth:
  providers:
    antigravity:
      advertise-http11-alpn: true
      preserve-gemini-tool-schemas: true
      preserve-gemini-max-output-tokens: true
      connection-pool:
        enabled: true
        idle-conn-timeout: "90s"
        share-with-probes: true
```

The first three options were already enabled for the earlier payload comparison. The three pool settings were newly enabled for this experiment. No default or Go implementation change was needed. `share-with-probes` brings compatible catalog requests onto the inference transport; it is not a claim that every OAuth/control-plane request now shares one transport. Pool capacity and concurrency behavior were not established as App-equivalent.

The test credential was also configured to use the same existing local HTTP-proxy entry as the App. Previously CPA had no explicit credential proxy and used a TUN path. This establishes different local routing, not necessarily different public egress IPs. Do not copy the workstation-specific proxy address into another deployment without checking that environment.

An idle connection timeout is not a periodic heartbeat. No TCP keepalive timer or synthetic periodic ping was added.

## Periodic and event-related requests

| App endpoint | Observed behavior |
|---|---|
| `aicode.googleapis.com/v1alpha:fetchConfig` | 11 calls; first interval 57.482 seconds, subsequent intervals approximately 60 seconds |
| `daily-cloudcode-pa.googleapis.com/v1internal/cascadeNuxes` | Six calls; intervals 119.977–120.010 seconds, including while idle |
| `…/v1internal:fetchUserInfo` | Two adjacent startup calls, then gaps of 311.553 and 330.529 seconds |
| `…/v1internal:loadCodeAssist` | Three calls, gaps of 313.236 and 330.548 seconds; final call interrupted during App shutdown |
| `…/v1internal:fetchAvailableModels` | Two calls separated by 358.337 seconds; insufficient evidence of a fixed interval |
| `play.googleapis.com/log` | 17 calls with variable intervals |
| `…/v1internal:recordTrajectoryAnalytics` | Two calls following the two main-model inferences |

Startup also included user/token information, experiment configuration, and extension search. The first conversation turn included a Flash Lite auxiliary inference and a trajectory-ACL request. Proximity to an inference was not sufficient to classify a call as turn-triggered: the longer trace established that `cascadeNuxes` continued at approximately 120-second intervals.

No generic `/heartbeat` HTTP endpoint was observed within the covered hosts and window. This does not exclude other hosts, conditional flows, local RPCs, or transport-level keepalive. Static `Heartbeat` symbol names alone do not establish a live call.

These endpoint observations are not instructions to fabricate telemetry. Implementing a functional background RPC would require its actual semantics, response handling, trigger conditions, retry behavior, and cancellation lifecycle. Copying a timer alone would not reproduce the runtime.

## Validation and restoration

The existing focused pool ownership, shared-probe transport, observed-App ALPN, and transport-cache separation tests passed. The observed short-mode inference and both pooled inferences returned HTTP 200 / `OK`.

The first request immediately after restoring the ordinary build returned a local `model_not_found` 400 during initialization. The configuration used lazy catalog discovery, so polling `/v1/models` alone did not establish readiness. A subsequent real inference returned 200 / `OK`; another clean restart followed by a real inference after account-directory initialization also returned 200 / `OK`, and the target was then present in the model registry. The exact first-start internal race was not independently reproduced or claimed fixed. Direct diagnostics using the CPA transport returned catalog HTTP 200 through both the existing HTTP proxy and the original route.

The HTTP observer and native metadata sampler were stopped. The official App was restored without observation proxy/CA environment. The ordinary CPA build remained loopback-only with the tested pool and existing-proxy configuration. No production deployment was performed.

Outstanding gaps include raw JSON encoding, complete agent context, multi-turn/tool/cancel/retry behavior, background-response semantics, DNS, TCP details, TLS resumption, and account authorization/history. The [earlier request comparison](antigravity-desktop-2390-comparison.md) documents equal-input JSON coverage and its byte-level limits. A protocol comparison cannot establish the provider's account-enforcement trigger or a no-suspension guarantee.
