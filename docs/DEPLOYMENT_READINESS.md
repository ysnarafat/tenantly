# Deployment readiness — 2026-12-19

This record covers the pilot hardening work and the checks needed before exposing a deployment. It does not record a production deployment.

## Changes ready for review

- Password recovery uses the existing SMTP transport, complete English/Bangla pages, neutral responses, strict throttling, atomic token redemption and a no-referrer policy to keep recovery URLs out of asset request headers.
- Property assignments govern manager access, including lists, direct URLs, referenced mutation IDs, billing, financial reports and documents. Organization membership and account status are rechecked on requests.
- Login and token refresh use the selected organization's role. New users and primary-role updates maintain membership in the same transaction.
- Documents support properties, buildings, tenants and leases, including the existing attachment tables. Uploads are limited to supported PDF/image content and 10 MB. Image previews use local blob URLs allowed by the customer portal's CSP.
- Zero electricity charges work through the API. Missing or negative values are rejected.
- `migrate down` rolls back one migration. Verification now tests command packages too.
- Production frontend builds avoid a Google Fonts inlining request, and frontend proxies allow the supported upload size.

## Verification

All checks below passed on 2026-12-19. Database-backed tests used local dedicated test databases and isolated schemas.

| Check | Result |
|---|---|
| `node scripts/verify.mjs all` | Passed: Go formatting, vet, all-package tests and build; frontend formatting, both lint targets, both production builds and both test suites; notification build with warnings treated as errors. |
| Customer portal tests | 676 passed. |
| Operations portal tests | 15 passed. |
| Notification tests | 21 passed, zero skipped, including PostgreSQL integration tests. |
| Workflow browser checks | 16 passed across desktop, Pixel 7 and the 360px mobile viewport, including login setup. |
| Production-build recovery/referrer checks | 12 passed across the same three viewports, served by nginx. |
| Final customer production build | Passed again after the no-referrer policy change. |
| nginx configuration | All three changed configurations passed validation; the active frontend configuration also served the production browser checks. |
| English/Bangla translation keys | 1,207 leaf keys in each language; no mismatches. |

The complete API workflow covers property/building/unit/tenant/lease creation, manager assignment, billing, a zero electricity charge, idempotent monthly generation, partial/full payments, receipt PDF and financial reports. Access regressions cover unassigned and foreign properties, shared-tenant financial history, scoped tenant counts, dashboard cache isolation, revoked assignments and stale memberships. Reset-token cleanup is also checked with a non-UTC PostgreSQL session.

**Build warnings:** the customer initial bundle is 955.08 kB against the 500 kB warning threshold. Existing component-style warning budgets and a login icon content-projection warning remain; builds complete without errors. The operations build completes without those warnings, and the notification build reports zero warnings/errors.

The disposable browser database, API/frontend processes and nginx verification container were removed after testing.

Commands:

```bash
node scripts/verify.mjs all
cd src/backend/notification-service
dotnet test TenantlyNotificationService.sln --no-restore
```

Browser lifecycle checks, with an API/frontend running against a disposable development database:

```bash
cd src/frontend
npx playwright test e2e/password-recovery.spec.ts e2e/property-access-documents.spec.ts --project=chromium
```

The Playwright defaults match the documented development administrator. Override `E2E_USERNAME` and `E2E_PASSWORD` for another dedicated test account. Do not run mutating browser tests against production or customer data.

## Database upgrade

Take a backup first. Startup applies pending migrations automatically; they can also be applied explicitly from `src/backend/api`:

```bash
go run cmd/migrate/main.go up
```

- **000009** creates property-manager assignments and tenant draft ownership, backfills missing primary memberships without replacing existing roles, and invalidates previously unused reset tokens. Managers have no assignments by default.

An administrator assigns a manager from the property's detail page. New tenants created by a manager are visible to that creator before a lease connects them to a property.

`go run cmd/migrate/main.go down` now rolls back exactly one migration. Property and building file selection is available in the dialogs while upload storage is deferred. Tenant and lease document uploads remain available.

If a database already applied the removed portfolio attachment migration, reconcile its migration history before deploying this release. Back up any stored documents before rolling it back with the release that still contains the migration.

## Deployment inputs

Set production values using the existing environment/secrets mechanism:

- Database credentials, `JWT_SECRET`, `NID_ENCRYPTION_KEY`, `NID_HASH_PEPPER`.
- `ENVIRONMENT=production`, HTTPS frontend origins, `CORS_ALLOWED_ORIGINS`, the externally reachable `PUBLIC_APP_URL`, and HTTPS `INVITATION_APP_URL` for the customer portal.
- SMTP credentials and a verified `FROM_EMAIL`. No real mailbox delivery is performed by the automated tests.
- HTTPS reverse proxy and secure cookies, including the appropriate trusted-proxy configuration for the deployment.

Before public exposure, provision a real Operations Portal administrator and disable or rotate all documented development accounts. Legacy migrations create those accounts; removing credential examples from the login page does not remove database users. Do not run the development seed command against a shared or production deployment.

After deployment, use a controlled account to verify actual email delivery and the public reset link, sign in with each intended role, assign a manager, and upload/download a sample document through HTTPS. Automated local checks cannot establish external mailbox delivery, DNS or public TLS configuration.

## Deferred pilot scope

The customer admin placeholders remain excluded from routing. Shops and PDF/XLSX report exports remain deferred; CSV is the supported export. Attachment metadata editing, maintenance/ticketing and global session invalidation after password reset are not included. See [MVP_PILOT_PLAN.md](MVP_PILOT_PLAN.md).
