# Design: observed usage as a third input to `pike compare` (#226)

Status: first slice implemented (`src/observed.go`): `--observed`, `--observed-window`,
`--observed-file`, using `GenerateServiceLastAccessedDetails` at action level, falling back to
service level. Access Analyzer and open questions 3-4 below are still open. The talk
(Niu et al., "Too Many Findings, Not Enough Meaning") has no public slides or abstract found yet.

## Problem

`pike compare` diffs two things: the permissions the IaC needs (`iacBag`) and
the deployed policy (a managed policy ARN today, `compareAWSRole`). A single
diff cannot tell apart three different situations:

| Class | Required by IaC | Granted | Used | Meaning |
|---|---|---|---|---|
| Missing | yes | no | - | deploy will fail |
| Remove candidate | no | yes | no | over-grant |
| Drift | no | yes | yes | something else uses the role, or the IaC is incomplete |

The talk compares configured and observed actions per role over 30 days and
treats gaps as **review candidates, never automatic removals**. Pike should do
the same: this input only ever produces advice, never changes the exit code on
its own.

## Proposed behaviour

New AWS-only flag on `compare`:

    pike compare -d . -a <policy-arn> --observed [--observed-window 30d]
                 [--observed-file usage.json]

- Without `--observed` nothing changes (default behaviour and exit codes stay
  as they are).
- With it, after the existing diff, print the three classes above. Exit code
  is still driven only by the existing "missing" diff (and `--strict`).
- `--observed-file` is the credential-less equivalent of `--target-file`
  (#14): a saved usage export, so CI can diff without calling AWS.

## Data source options

| Source | Granularity | Setup | Verdict |
|---|---|---|---|
| `iam:GenerateServiceLastAccessedDetails` + `GetServiceLastAccessedDetails` | service; action-level only for a subset (mostly S3, IAM, EC2, Lambda management actions) | none | **default**: cheap, but coarse |
| IAM Access Analyzer unused-access findings | action level, per role, with configurable window (1-365d) | analyzer must exist; paid tier | best fidelity, opt-in |
| CloudTrail Lake query export | action level, any window retained | event data store, cost | `--observed-file` input only, no direct integration |

Recommendation: implement `GenerateServiceLastAccessedDetails` first because it
works against any account today, and report at service granularity when action
data is missing, saying so rather than implying action-level confidence.
Access Analyzer second. CloudTrail only via the file format.

## Constraints

- Last-accessed data is keyed by **principal** (role/user), not by managed
  policy. `compare` currently takes a policy ARN, so we must resolve the
  entities the policy is attached to (`ListEntitiesForPolicy`) and choose or
  merge. Open question: one policy attached to several roles; union of usage
  is the safe answer, but flag it.
- Tracking has retention limits (last-accessed: 400 days; actions recorded
  only since tracking began), and some services/actions are not tracked.
  "Not used" must read as "not observed", never "unused".
- The permissions IAM records are service-prefixed API actions, while pike's
  bag uses `service:Action` too for AWS, so the mapping is direct; GCP has no
  equivalent in scope here.
- Rarely used but essential actions (disaster recovery, annual jobs) will land
  in "remove candidates". The window flag and wording must make that clear.
- Escalation-class permissions found in the "drift" class deserve a callout:
  something is using an escalation permission that IaC doesn't explain.

## Open questions

1. Is service-level default acceptable, or is it too coarse to be useful?
2. Resolve entities from the policy ARN automatically, or take `--role`?
3. Should "remove candidates" feed `pike scan --output split` / `audit`?
4. Where does the output go: text only, or also the JSON used by library
   consumers (`CollectAuditFindings`-style export)?

## Out of scope

- Automatic policy rewrites from usage data.
- GCP (Policy Intelligence / IAM Recommender could be a later, separate input).
