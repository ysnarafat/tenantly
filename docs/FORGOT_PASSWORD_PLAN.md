# Password recovery implementation

Implemented on 2026-12-19. This replaces the earlier proposed implementation plan.

## Flow

1. `/forgot-password` accepts an email and calls `POST /api/v1/auth/reset-password`.
2. The API stores a random, one-hour reset token and sends a link through the existing STARTTLS SMTP sender used for invitations.
3. The request page displays the same neutral success message for unknown, inactive and active accounts. Mail delivery failures are logged without the recipient or token, and do not change that response.
4. The link opens `/reset-password?token=...`. The page reads the token into memory and removes it from the address bar, validates the new password and confirmation, and submits to `POST /api/v1/auth/confirm-reset-password`.
5. Token redemption and password replacement run in one database transaction. Expired, reused or concurrently redeemed tokens cannot replace the password.
6. The success page links back to sign-in. Missing, invalid and expired links offer a replacement-link action.

The customer page and nginx use a no-referrer policy, so font and image requests do not carry recovery URLs. Browser regression tests verify that asset requests omit the referrer header.

Both endpoints share a limit of five requests per minute per client IP, in addition to the API-wide limiter. Reset-token timestamps are written and compared in UTC.

## Configuration

Reuse the existing settings:

- `INVITATION_APP_URL`: customer-portal base URL, also used to construct reset links. Production requires a public HTTPS URL.
- `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `FROM_EMAIL`: SMTP delivery and verified sender configuration.

Reset tokens are never printed to application logs. Local integration tests inject a mailbox implementation instead of contacting an external provider.

The .NET notification queue remains for tenant notifications; user recovery messages use the API's established email interface and SMTP implementation.

## Tests

- API service tests cover delivery failures, inactive/unknown accounts, email link encoding and password confirmation.
- Repository integration tests cover expiry, inactive users, token reuse and concurrent redemption.
- Router integration tests request a link, capture it in the test mailbox, reject a weak password, set a new password, reject the old password and prevent reuse. They also exercise the shared rate limiter.
- Angular tests cover validation, pending submissions, neutral success, throttling, token handling and invalid links.
- Playwright checks cover the request page, reset success, missing links and removal of the token from the address bar.

## Deployment notes

Migration 000009 invalidates old unused reset tokens because the earlier flow did not deliver them and wrote timezone-dependent expiry timestamps. New links use the corrected flow.

Live provider delivery, spam placement and the public reset URL require a deployment-environment smoke check. Existing login sessions retain their normal expiry after password reset; global session invalidation remains outside this pilot scope.
