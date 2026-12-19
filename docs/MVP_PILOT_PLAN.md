# Tenantly — MVP and pilot release plan

Reviewed against the implementation on 2026-12-19. Deployment configuration and verification results are recorded in [DEPLOYMENT_READINESS.md](DEPLOYMENT_READINESS.md).

## Pilot scope

Start with 1–3 organizations and the complete rental workflow:

**Property → Building → Unit → Tenant → Lease → Billing → Collection → Receipt → Reports**

The supported pilot roles are ORG_ADMIN, Admin, PropertyManager and Accountant. SUPER_ADMIN uses the separate Operations Portal.

## Pilot gaps addressed

| Area | Implemented behavior |
|---|---|
| Password recovery | Email request and password-reset pages; existing SMTP transport; neutral request responses; strict rate limits; one-hour UTC expiry; atomic, single-use redemption. |
| Manager assignments | Admins assign and remove managers on property details. Managers see assigned properties, buildings, tenants, leases, bills, payments, documents and financial summaries. |
| Role changes and organization switching | Requests revalidate membership. Refresh preserves the selected organization and reads its current role. User creation and primary-role edits maintain membership atomically. |
| Organization isolation | Direct resource access, referenced IDs in mutations and bulk requests, collections, reports and downloads are scoped. Platform tokens cannot access customer data. |
| Attachments | Upload, list, image preview, download and delete for properties, buildings, tenants and leases. Existing tenant/lease files remain available. The API validates content and enforces a 10 MB limit. |
| Property/building forms | Unsaved forms explain where to add documents after saving; files are no longer staged and silently discarded. Actual document management is on detail pages and in Documents. |
| Dead screens and exports | Stub admin routes remain excluded. Shops redirects to Properties. Reports expose the supported CSV export. |
| Demo data | Lease-service demo records and login credential examples are absent from the customer flows. Development seed accounts still require deployment preparation; see the deployment record. |
| Billing | Explicit zero electricity amounts are accepted; missing and negative amounts are rejected. |
| Migration rollback | The CLI `down` command rolls back one migration, preserving earlier application data. |
| Build reliability | Production builds do not retrieve Google Fonts for inlining. Browsers can use the existing font URLs and fallbacks. |

## Release gate

Run `node scripts/verify.mjs all` with the required toolchains, dependencies, ChromeHeadless and dedicated PostgreSQL test databases available. The API verification includes command-package tests as well as internal packages.

Regression coverage includes:

- A real API workflow from organization-admin property creation through manager assignment, lease billing, partial/full collection, receipt PDF and reports.
- Cross-organization and unassigned-property access, financial aggregates, shared-tenant payment history, membership changes and assignment revocation.
- Recovery delivery to an injected test mailbox, neutral unknown-account responses, password policy, expired/reused tokens, concurrent redemption and rate limiting.
- Upload content/size validation, existing attachment endpoints, document downloads/deletion and access after revocation.
- Both new migration pairs and the actual CLI rollback command against isolated schemas.
- Customer and operations builds, lint and unit/browser tests; notification build and tests.
- Playwright recovery, property-assignment and document lifecycle checks against a disposable local database.

## Deployment preparation

Provide production secrets, HTTPS origins and SMTP credentials; provision a real platform administrator; disable or rotate development seed accounts; take a database backup before migrations. SMTP delivery to a real mailbox and public HTTPS behavior must be checked in the deployment environment.

PropertyManager accounts start without property access until an administrator assigns them. Existing primary-organization access is backfilled into memberships during the upgrade, without overwriting existing membership roles.

## Deliberately outside the pilot

- Shops/commercial-unit workflows beyond the existing generalized unit model.
- PDF/XLSX report exports; CSV is available.
- Attachment metadata editing and archiving.
- Customer-portal stub admin pages: organization detail/edit, audit viewer, bulk import and admin promotion.
- Maintenance/ticketing, market benchmarks, AI features and spreadsheet onboarding.
- Invalidating every existing access/refresh session after a password reset. Existing sessions retain their configured expiry; reset links themselves are single use.

## Pilot follow-up

Onboard the first organizations, follow a real collection cycle and measure the time from opening the due list to sharing a receipt. Test partial payments and explain the remaining balance in Bangla and English. Use that feedback to prioritize monthly statements, dashboard work-list links and spreadsheet onboarding.
