# Preview Circle · 0.12

Preview Circle lets two approved accounts test one fixed DirectML workload
without exchanging a pairing code. The first live proof in this repository
used private pairing. This guide describes the next acceptance test.

## Access and consent

| Step | Who decides | What changes |
| --- | --- | --- |
| Register a PC | Provider | A passing local GPU check and browser sign-in bind the signed report to its owner. |
| Review a GPU | Operator | An approved report qualifies that device for a trial. Sharing stays off. |
| Join Preview Circle | Each user and an operator | Membership lets a requester see other members' current offers. Providers need membership to offer capacity. |
| Allow one Circle sample | Provider, on the PC | The agent signs a single-use offer for at most 15 minutes. |
| Run Circle sample | Requester | The server reserves one eligible GPU and queues the built-in four-row sample for that offer. |

The operator uses the existing `hyperlooms-operator` realm role. Permission
checks use the verified token and issuer-scoped subject. A display name is
only a label. Membership decisions are revision-checked and recorded in
`preview_membership_history`. There is one moderated Circle, named
`preview`. It has no public directory.

## Controlled rollout

1. Follow the [registration guide](provider-registration.md) for Keycloak,
   the hosted API flags and private device review. Start with an isolated
   database. Before a hosted upgrade, back up the core database and drain
   active jobs.
2. Upgrade the MariaDB core through Flyway V7, then the web app and Windows
   agent together. V7 adds membership, history and allocation tables and
   three columns on `hosted_trials`. Existing grants retain private scope.
   Membership starts empty. No per-device environment variable is needed.
3. On **Machines → Preview Circle**, requester A and provider B each choose
   **Request Circle access**. A reviewer opens **Review memberships**,
   checks the account labels and approves the two requests. Only B needs
   to register hardware and obtain a GPU approval.
4. On B's PC, open **Compatibility** after the local check passes. Choose
   **Allow one Circle sample** and read the confirmation. **Allow one job**
   still reserves the PC for its own workspace and runs natively. Use the
   [0.13 development agent](circle-isolation.md) on Windows x64 for this
   rehearsal. Check the version first. Older clients can run Circle work
   without isolation. Test **Pause sharing** and **Stop sharing** on
   separate offers.
5. A opens **Machines → Preview Circle**. Choose automatic selection or
   select a specific offer by its temporary ID. **Run Circle sample** sends
   a server-generated linear regression sample with 20 rounds. A can see
   progress and download the result in **Job activity**. Verify the result
   with [the independent checker](../../scripts/check-directml-sample.py).

## Matching and failure cases

- A fresh offer requires an active provider, a matching approved review,
  a verified available PC, a recent heartbeat and an unexpired agent poll.
  Members see up to 50 offers with GPU model, memory and a random offer ID.
  The list refreshes every 15 seconds while visible. A member cannot select
  their own offer.
- Automatic matching picks the oldest eligible grant. A pin is exact. When
  an offer expires or another requester takes it, no job is queued. A new
  offer requires a new local confirmation. Private submissions cannot
  reserve a Circle grant.
- A requester-scoped request ID makes a retry of a matched submission return
  the same job. The reservation, input staging and queue transition share
  one MariaDB transaction. The general scheduler cannot claim these jobs.
- Removing either member expires affected grants. A waiting reservation is
  canceled on cleanup. An active lease can no longer renew or submit a
  result, and expires under the existing lease policy. Leaving and rejoining
  does not reopen an old offer. Results remain requester-only.
- Verify with a third account outside the Circle. It should see zero offers
  and should be unable to submit or retrieve the result. Repeat with two
  eligible providers, a stale pin and an interrupted agent.

## Local verification

`MariaDbPreviewIntegrationTest` exercises signed messages and simulated
results against MariaDB. The opt-in concurrency test commits fixtures so
two independent transactions can race. Set
`HYPERLOOMS_DISPOSABLE_CIRCLE_RACE=true` only against a fresh disposable
test database and discard it after the run. Browser tests use simulated
API responses. A real two-account GPU run remains a separate release check.

For restart recovery set `HYPERLOOMS_DISPOSABLE_CIRCLE_RESTART=true` in the
same disposable environment and run the entire `MariaDbPreviewIntegrationTest`
class. It commits a result, rebuilds the Spring application context and
connection pool, then asks for the receipt again. Verify one success event
and identical artifact bytes. Run once per clean database. This rehearsal
does not restart the deployed Render service.

**Machines → Compute Passport** shows only the owner's finished attempts in
the last 30 days for each PC. A canceled attempt, an expired lease or lost
node, and a failed run have separate counts. Waiting without an attempt adds
no record. The counts do not assign blame or affect matching. Requester
names, inputs and output are excluded.

## Evidence for a release decision

Keep the private pairing rehearsal separate. An owner running a job on a
friend's PC paired to the owner's account still exercises just one account.

| Check | Evidence required |
| --- | --- |
| Website | The published site serves the registration page and the signed-in Machines tab shows Preview Circle. An operator can review memberships, an ordinary user cannot. |
| Accounts | Use separate browser profiles. A and B have different account identities. B owns the registered GPU. Both are approved members. No pairing code is exchanged. |
| Provider consent | B uses the intended agent build, passes the physical GPU check and opts into a Circle sample. A sees one temporary offer. B cannot select it. |
| Result | A runs the sample, sees the same job finish and downloads its JSON. The sample checker passes. B and an outsider cannot download A's result. |
| Allocation | With two eligible providers, check automatic selection and then a fresh pinned grant. An expired pin must never switch providers. |
| Stop and recovery | On fresh grants, interrupt the provider before matching and during work. Check withdrawal, cancellation and late output after API restart. Only one completion may be stored. |

Record the test date, app and agent versions, GPU and driver, job ID,
checker outcome and stop outcome in a private run log. Omit credentials,
tokens and personal details. An integration test with simulated accounts
or a local AppContainer smoke test cannot replace this evidence.
