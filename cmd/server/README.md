# server

HTTP server entry point for the RDS Maintenance Machine.

## Usage

```bash
# create .env and configure aws credentials
cp .env.example .env

# build and run directly
export AWS_REGION=us-east-1
export AWS_PROFILE=your-profile
make build-server
./var/dist/server
```

The server loads configuration from environment variables and `.env` file (if
present). See the main [README](../../README.md) for configuration options.

## Authentication

Set `APP_ADMIN_TOKEN` to require an `Authorization: Bearer <token>` header on
every `/api/` and `/server/` request. The UI asks for the token and keeps it for
the browser tab. Without it the API is open and the server logs a warning at
startup, so run it locally on your machine where AWS credentials are configured.

## Other Entry Points

### cmd/demo

Demo mode (`cmd/demo/`) runs a mock RDS API server for testing the UI and
operations without affecting real AWS infrastructure.
