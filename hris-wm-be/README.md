# hris-wm-be

Backend API for HRIS WM Module 01 (Core Access & Navigation), built with Go and Gin.

## Run

```sh
Copy `.env.example` to `.env` and create a dedicated local PostgreSQL database. Commands load `.env` automatically; shell variables take precedence.

```sh
go mod download
make migrate-up
go run ./cmd/bootstrap
go run .
```

The API listens on `127.0.0.1:5202` by default. Set `APP_ADDR` to override it.

- `GET /v1/health` — database readiness check
- `POST /v1/auth/login`, `POST /v1/auth/refresh`, `POST /v1/auth/logout`
- `GET /v1/auth/session`, `GET /v1/me`, `GET /v1/home`, `GET /v1/my-requests`

Bootstrap reads `ADMIN_EMAIL`, `ADMIN_NAME`, and `ADMIN_PASSWORD` (12–72 bytes), creates only a new system-managed Superadmin, and refuses to modify an existing account. Clear the password from the environment afterwards. Migrations are explicit and never run during server startup.

Create User uses an active, unlinked Employee Directory record. Configure `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, and `SMTP_FROM` before creating accounts; the SMTP server must support STARTTLS. The backend generates a temporary password, emails it to the employee's company address, and requires a new password on first login. Failed delivery keeps the account inactive; an admin can resend activation. Temporary passwords expire after 24 hours and are never returned by the API.

For local Postman role checks, set `APP_ENV=development` and `DEV_SEED_PASSWORD` (12–72 bytes), then run `make seed-dev`. This creates `employee@example.test`, `hr@example.test`, `ga@example.test`, and `manager@example.test` only in a database whose name ends in `_dev` or `_test`; it never resets an existing account. Use the supplied password for these users and clear it afterwards. Do not expose these fixtures in deployed environments.

No HRIS modules, database, or business rules have been added yet.
