# Local development

The current `scripts/dev-setup.sh` launches the API and both Angular portals as
background processes. PostgreSQL must already be running. It does not start the
notification worker, install dependencies, check HTTP readiness, or implement a
`--check` option.

## Requirements

- Bash, Go 1.27.5+, Node compatible with Angular 21, and npm.
- Run `npm ci` from `src/frontend` before the first launch.
- Configure the intended development database credentials in `.env`.

The launcher copies the root `.env.example` when root `.env` is missing. It does
not export that file to child processes. The API starts from `src/backend/api`,
so a legacy `.env` there takes precedence during its dotenv lookup. Exported
variables take precedence over dotenv values. Check both locations if settings
appear inconsistent, and use development data only: API startup applies migrations.

## Start

From the repository root:

```bash
# auto lets Go select/download the version required by go.mod when the installed
# version is older or the machine otherwise uses GOTOOLCHAIN=local.
GOTOOLCHAIN=auto bash scripts/dev-setup.sh
```

| Process | URL |
|---|---|
| API | http://localhost:8080 |
| Customer portal | http://localhost:4200 |
| Operations portal | http://localhost:4300 |

The launcher prints process IDs and a temporary directory containing `api.log`,
`frontend.log`, and `operations.log`. Its startup message confirms that commands
were launched, not that they stayed running. Check logs and responses:

```bash
curl -f http://localhost:8080/health
curl -I http://localhost:4200
curl -I http://localhost:4300
ss -lntp '( sport = :8080 or sport = :4200 or sport = :4300 )'
```

Stop existing instances before launching another set. The current script does not
clean up other launched processes if one service fails.

## Notification worker

Use the .NET 8 SDK and the same development database. The worker does not load the
repository's dotenv files automatically; provide its .NET configuration explicitly.
For a local database using the example credentials:

```bash
ConnectionStrings__DefaultConnection='Host=localhost;Port=5432;Database=tenantly;Username=postgres;Password=password;Timezone=UTC' \
  dotnet run --project src/backend/notification-service/TenantlyNotificationService.csproj
```

Start it after migrations have completed. Configure `Notifications__Email__*` and
`Notifications__Sms__*` for controlled development contacts: the worker processes
pending queue rows and can send real messages when provider credentials are present.
See the service README for its current behavior and settings.
