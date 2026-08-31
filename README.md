# Chirpy

Chirpy is a Twitter-like social media API built in Go. Users can create accounts, post chirps (short messages), manage their profiles, and earn Chirpy Red status through premium upgrades.

## What You Can Observe

- User authentication with JWT tokens and refresh tokens
- Chirp creation, retrieval, and deletion with author filtering
- User profile management with email and password updates
- Chirpy Red premium status system
- Polka webhook integration for premium upgrades
- Comprehensive error handling and validation

## Setup

### Prerequisites

- Go 1.22 or later
- PostgreSQL
- sqlc for SQL code generation
- Goose for database migrations

### Installation Steps

1. Clone the repository and navigate to the project directory:
```bash
cd /path/to/chirpy
```

2. Install Go dependencies:
```bash
go mod download
```

3. Set up your PostgreSQL database and configure the connection:
```bash
# Create a .env file with your database URL and JWT secret
echo "DB_URL=postgres://user:password@localhost/chirpy_db" > .env
echo "JWTSECRET=your_secret_key_here" >> .env
echo "POLKA_KEY=your_polka_api_key_here" >> .env
```

4. Run database migrations using Goose:
```bash
goose -dir sql/schema postgres "$DB_URL" up
```

5. Generate Go code from SQL queries using sqlc:
```bash
sqlc generate
```

6. Build and run the server:
```bash
go run main.go
```

The server will start on `http://localhost:8080`.

## API Endpoints

### User Management

#### POST /api/users
Create a new user account.

Request body:
```json
{
  "email": "user@example.com",
  "password": "password123"
}
```

Response (201):
```json
{
  "id": "uuid",
  "created_at": "2026-08-31T...",
  "updated_at": "2026-08-31T...",
  "email": "user@example.com",
  "is_chirpy_red": false
}
```

#### POST /api/login
Authenticate a user and receive access and refresh tokens.

Request body:
```json
{
  "email": "user@example.com",
  "password": "password123",
  "expires_in_second": 3600
}
```

Response (200):
```json
{
  "id": "uuid",
  "created_at": "2026-08-31T...",
  "updated_at": "2026-08-31T...",
  "email": "user@example.com",
  "is_chirpy_red": false,
  "token": "jwt_token_here",
  "refresh_token": "refresh_token_here"
}
```

#### PUT /api/users
Update user email and/or password. Requires Bearer token authentication.

Request headers:
```
Authorization: Bearer <access_token>
```

Request body:
```json
{
  "email": "newemail@example.com",
  "password": "newpassword123"
}
```

Response (200):
```json
{
  "id": "uuid",
  "created_at": "2026-08-31T...",
  "updated_at": "2026-08-31T...",
  "email": "newemail@example.com",
  "is_chirpy_red": false
}
```

#### POST /api/refresh
Get a new access token using a valid refresh token.

Request headers:
```
Authorization: Bearer <refresh_token>
```

Response (200):
```json
{
  "token": "new_jwt_token_here"
}
```

#### POST /api/revoke
Revoke a refresh token to log out a user.

Request headers:
```
Authorization: Bearer <refresh_token>
```

Response: 204 No Content

### Chirp Management

#### POST /api/chirps
Create a new chirp. Requires Bearer token authentication.

Request headers:
```
Authorization: Bearer <access_token>
```

Request body:
```json
{
  "body": "This is my chirp!"
}
```

Response (201):
```json
{
  "id": "uuid",
  "created_at": "2026-08-31T...",
  "updated_at": "2026-08-31T...",
  "body": "This is my chirp!",
  "user_id": "uuid"
}
```

#### GET /api/chirps
Retrieve all chirps or filter by author. Supports sorting.

Query parameters:
- `author_id` (optional): Filter chirps by a specific author UUID
- `sort` (optional): Sort order - `asc` (default) or `desc`

Examples:
```
GET /api/chirps
GET /api/chirps?author_id=uuid
GET /api/chirps?sort=desc
GET /api/chirps?author_id=uuid&sort=asc
```

Response (200):
```json
[
  {
    "id": "uuid",
    "created_at": "2026-08-31T...",
    "updated_at": "2026-08-31T...",
    "body": "This is my chirp!",
    "user_id": "uuid"
  }
]
```

#### GET /api/chirps/{chirpID}
Retrieve a single chirp by ID.

Response (200):
```json
{
  "id": "uuid",
  "created_at": "2026-08-31T...",
  "updated_at": "2026-08-31T...",
  "body": "This is my chirp!",
  "user_id": "uuid"
}
```

#### DELETE /api/chirps/{chirpID}
Delete a chirp. Only the author can delete their own chirps. Requires Bearer token authentication.

Request headers:
```
Authorization: Bearer <access_token>
```

Response: 204 No Content

### Polka Integration

#### POST /api/polka/webhooks
Webhook endpoint for Polka to upgrade users to Chirpy Red status.

Request headers:
```
Authorization: ApiKey <polka_api_key>
```

Request body:
```json
{
  "event": "user.upgraded",
  "data": {
    "user_id": "uuid"
  }
}
```

Response: 204 No Content

### Admin Endpoints

#### POST /admin/reset
Reset the database and file server hit counter (development only).

Response (200):
```
The value is now 0
```

#### GET /admin/metrics
View the number of times the file server has been hit.

Response (200):
```html
<html>
  <body>
    <h1>Welcome, Chirpy Admin</h1>
    <p>Chirpy has been visited N times!</p>
  </body>
</html>
```

#### GET /api/healthz
Health check endpoint.

Response (200):
```
OK
```

## Error Handling

All endpoints return appropriate HTTP status codes:
- 200: Success
- 201: Created
- 204: No Content
- 400: Bad Request
- 401: Unauthorized
- 403: Forbidden
- 404: Not Found
- 405: Method Not Allowed
- 500: Internal Server Error

Error responses include a JSON body with an error message:
```json
{
  "error": "Error description here"
}
```

## Running Tests

Run the test suite with:
```bash
bootdev run
```

This executes the lesson tests that validate all endpoints and functionality.

## Database Migrations

Database migrations are located in `sql/schema/`. They are managed by Goose.

To create a new migration:
```bash
goose -dir sql/schema create <migration_name> sql
```

## SQL Queries

SQL queries are defined in `sql/queries/` and are processed by sqlc to generate Go code.

To regenerate Go code after modifying SQL queries:
```bash
sqlc generate
```

## Project Structure

```
chirpy/
├── main.go                 # Main application and endpoint handlers
├── go.mod                  # Go module definition
├── sqlc.yaml              # sqlc configuration
├── sql/
│   ├── queries/           # SQL query definitions
│   │   ├── chirps.sql
│   │   ├── users.sql
│   │   └── refresh_token.sql
│   └── schema/            # Database migration files
├── internal/
│   ├── auth/              # Authentication utilities
│   │   └── password.go
│   └── database/          # Generated database code
│       ├── models.go
│       ├── chirps.sql.go
│       ├── users.sql.go
│       └── refresh_token.sql.go
├── assets/                # Static assets
└── index.html             # Frontend HTML
```

## Development Notes

- All passwords are hashed using Argon2id before storage
- JWTs are signed with HS256 and include expiration
- Refresh tokens are stored in the database with revocation support
- Chirps are limited to 140 characters
- Certain words (kerfuffle, sharbert, fornax) are automatically censored in chirps
