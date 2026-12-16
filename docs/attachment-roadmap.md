# Attachment implementation sequence

This sequence continues the attachment work on
`feat/tenant-lease-properties-attachments`. Each step should ship with its API,
frontend, migrations, documentation, and relevant security and regression tests
before starting the next step. The remaining steps below are planned functionality.

## Completed foundation

- Private, provider-independent storage and verified migration between locations.
- Shared document library with search, categories, descriptions, tags, and record links.
- Tenant, lease, property, building, unit, and payment transaction attachments.
- Expiry dates with upcoming and overdue in-app alerts.
- Organization-defined tenant and lease paperwork checklists.
- Upload validation, production antivirus scanning, current membership checks,
  bounded transfers, cleanup retries, and a local storage/database restore drill.

See [attachment storage and operating instructions](attachment-storage.md) for the
implemented behavior and production configuration requirements.

## 1. Document version history

**Outcome:** Staff can replace a document and inspect previous copies while knowing
which version applies to each record.

Implementation order:

1. Model a logical document separately from its immutable file versions. Preserve
   current file IDs, attachment routes, record links, and stored objects when
   introducing the model. Existing files become the first version.
2. Add an explicit replace action with an optional change note. Reuse upload limits,
   scanning, checksums, storage abstraction, cancellation, and retry handling. Publish
   a replacement only after its file is safely stored and its scan succeeds.
3. Track the selected version on each record relationship. Replacing a file for one
   tenant or lease must leave other records' selections intact. Offer an explicit
   choice when the user intends to update several linked records.
4. Show version number, uploader, upload date, change note, and selected version.
   Allow authorized users to inspect and download history. Selecting an older copy
   creates a recorded selection change and preserves the history.
5. Define retention before exposing permanent version deletion. Cleanup must retain
   every version referenced by a record, checklist, or retained history. Backups
   must cover historical objects as well as current objects.

Acceptance checks:

- Concurrent replacements cannot silently overwrite each other's selections;
  stale updates return a conflict with a reload path.
- Failed, canceled, or rejected uploads preserve the currently selected version.
- Retrying the same replacement cannot create duplicate versions.
- Shared files remain usable on other records after a replacement or removal.
- Historical downloads enforce the same organization and membership checks as
  current downloads. Provider migration and recovery preserve version history.

## 2. Document review and approval

**Depends on:** Immutable versions and explicit record selections from step 1.

**Outcome:** Staff can distinguish supplied paperwork from paperwork reviewed by an
authorized person.

Implementation order:

1. Introduce review decisions tied to an exact version and record relationship,
   with pending, approved, and rejected states. Capture reviewer, decision time,
   and an optional explanation. Preserve decisions as history.
2. Add explicit reviewer permissions using the existing organization role model.
   Revalidate membership and authorization when a decision is submitted. Define
   self-approval policy explicitly; require a different reviewer by default.
3. Add a review queue, version preview/download, and approve/reject actions. Show
   the decision beside the selected version in tenant and lease attachment views.
4. Keep the existing supplied-paperwork checklist count. Add a separately labeled
   reviewed count only when an organization enables review requirements. Replacing
   a version requires a fresh decision; approval must never carry over silently.
5. Treat expiry and security scan requirements as independent conditions. A human
   approval does not make an expired or unsafe version acceptable.

Acceptance checks:

- Another organization cannot read or submit decisions, including by guessing IDs.
- Read-only roles cannot review, and revoked reviewer access takes effect immediately.
- A decision made against a stale selection returns a conflict.
- Rejected documents retain their explanations and history. Resubmission creates a
  new version with a new pending review.
- The UI identifies the exact version reviewed and does not imply legal or identity
  verification beyond the recorded staff decision.

## 3. Time-limited tenant upload requests

**Depends on:** Version history and review behavior from steps 1 and 2.

**Outcome:** A tenant can submit requested paperwork through a limited link without
receiving general access to the organization's documents.

Implementation order:

1. Let authorized staff create a request for one tenant or lease and specific
   checklist requirements. Configure expiry, maximum submissions, and revocation.
2. Generate a cryptographically random token, store only its hash, and bind it to
   the request and organization. Display the link for staff to copy. Keep tokens
   out of application logs, analytics, and referrer headers.
3. Build a minimal public submission page. Reveal only the information necessary to
   fulfill that request. Provide upload progress, safe retry, and a clear submitted
   receipt without exposing existing private files or other tenant records.
4. Apply file validation, antivirus scanning, rate limits, request quotas, transfer
   deadlines, and bounded temporary storage to public uploads. Enforce expiry,
   revocation, and submission limits again when committing the submission.
5. Place submissions in a staff review queue. Staff explicitly accept a submitted
   version for a record and checklist item. Submission alone must not replace an
   approved selection or mark paperwork reviewed.
6. Start with copyable links and in-app status updates. Any future email or SMS
   delivery should use the notification service through its existing interfaces
   and require explicit product configuration.

Acceptance checks:

- Expired, revoked, exhausted, malformed, and unknown tokens grant no file access.
- Concurrent submissions cannot exceed the request quota; retries do not consume
  additional submissions or create duplicate versions.
- Revocation during an upload prevents the final submission from being accepted.
- Public requests cannot list or download existing attachments, select arbitrary
  organizations/records, or replace an approved version directly.
- Interrupted and rejected uploads are reclaimed, and request activity is auditable
  without recording bearer tokens or file contents.

## Delivery and validation

Keep storage references internal and continue using the storage interface for all
file operations. Use additive migration pairs and document any rollback that
would remove new metadata. Avoid holding database transactions during remote file
transfers or scans.

For each step, run the repository API verification command, the customer portal
production build and lint, and focused tests for new behavior. Include organization
isolation, stale authorization, concurrent updates, retry/cancellation, cleanup,
and migration compatibility where the step affects those paths. Keep English and
Bangla translations synchronized. Run a provider migration and recovery drill
when changing version retention or object references.

Before production rollout, validate private bucket access, scanner configuration,
backup retention, and recovery against the actual deployment. The local restore
drill verifies local mechanics; it does not substitute for deployment recovery.
