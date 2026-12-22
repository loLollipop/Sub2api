# Scheduled Codex evaluation

Adapted from `haowang02/cpa-plugin-codex-candy-eval` v0.4.9 at
`297523c6ec6a2765de49aa541a47d8f3a3f8eb3a` (MIT, see `LICENSE`).

The candy question and digit-boundary grader, captured Codex context and turn
builder, fingerprint algorithms, embedded reference bank, and conformance cases
come from that revision. `fingerprint/data/README.md` identifies the detector's
original source and license. Neither the CPA plugin ABI, its management API, nor
its installation scripts are required by Sub2API.

`eval.go` adapts the inspection script's same-run three-answer confirmations to
the existing per-plan pause ownership. `response.go` accepts completed assistant
text only. HTTP account authentication, protocol conversion and request policy
remain in `service/scheduled_test_codex_candy.go`.

Fingerprint attribution is probabilistic. Automatic comparison additionally
requires all three samples, a referenced model ID, and probability >= 0.80.
Incomplete, low-confidence or unreferenced results remain unknown. No model or
tool response is ever executed locally.
