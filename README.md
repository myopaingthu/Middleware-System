# Hospital Middleware System

Middleware that sits between hospital staff and the Hospital Information Systems (HIS)
they work with. Staff log in against their own hospital, look patients up in that
hospital's HIS, and search the records the middleware has stored — and they only ever
see the patients of their own hospital.

Go 1.25 · Gin · GORM · PostgreSQL 17 · nginx · Docker Compose

---

## Quick start

```bash
cp .env.example .env      # JWT_SECRET is required; the example value works for local use
make up                   # nginx + api + postgres + mock HIS
```

The API is then on <http://localhost> and the interactive API documentation on
<http://localhost/swagger/index.html>.

```bash
make down    # stop
make clean   # stop and drop the database volume
make help    # every available target
```

No local Go toolchain is needed — every Go command runs inside a container.

## Architecture

```
          ┌────────┐      ┌───────────────────────┐      ┌──────────────┐
 client ─►│ nginx  │─────►│  hospital-middleware  │─────►│ Hospital HIS │
          │  :80   │      │        :8080          │      │  (per code)  │
          └────────┘      └───────────┬───────────┘      └──────────────┘
       rate limiting,                 │
       security headers,        ┌─────▼──────┐
       request ids              │ PostgreSQL │
                                └────────────┘
```

Requests flow through four layers, each depending only on the one below it:

```
transport/http  → HTTP concerns: binding, auth middleware, error → status mapping
service         → business rules: registration, login, search, HIS sync
repository      → PostgreSQL access behind interfaces the services declare
domain          → entities, sentinel errors; knows nothing about HTTP or transport
```

## Endpoints

| Method     | Path                 | Auth   | Purpose                                                       |
| ---------- | -------------------- | ------ | ------------------------------------------------------------- |
| `POST`     | `/staff/create`      | –      | Register a staff account at a hospital                         |
| `POST`     | `/staff/login`       | –      | Exchange credentials for a bearer token                        |
| `GET`      | `/patient/his/{id}`  | Bearer | Look a patient up in your hospital's HIS and store them locally |
| `GET/POST` | `/patient/search`    | Bearer | Search the patients of your hospital                           |
| `GET`      | `/healthz`           | –      | Liveness probe                                                 |
| `GET`      | `/readyz`            | –      | Readiness probe (checks the database)                          |
| `GET`      | `/swagger/index.html`| –      | Interactive API documentation                                  |

Full request and response schemas: the Swagger UI.

## Walkthrough

```bash
# 1. Register a staff member at Hospital A
curl -X POST localhost/staff/create -H 'Content-Type: application/json' \
  -d '{"username":"somchai","password":"Str0ngPassw0rd","hospital":"hospital-a"}'

# 2. Log in
TOKEN=$(curl -s -X POST localhost/staff/login -H 'Content-Type: application/json' \
  -d '{"username":"somchai","password":"Str0ngPassw0rd","hospital":"hospital-a"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["data"]["access_token"])')

# 3. Pull a patient from Hospital A's information system
curl -H "Authorization: Bearer $TOKEN" localhost/patient/his/1234567890123

# 4. Search the stored records — by Thai name, English name, id, phone, email or date of birth
curl -G -H "Authorization: Bearer $TOKEN" localhost/patient/search --data-urlencode 'last_name=ใจดี'
curl -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  localhost/patient/search -d '{"first_name":"somchai","date_of_birth":"1990-05-21"}'
```

Available fixtures in the mock HIS: `1234567890123`, `9876543210987`, `1122334455667`,
`5544332211009`, passports `AA1234567` and `BB7654321`. The id `0000000000000` always
fails, so the retry and `502` behaviour can be seen against a running stack.

## Hospital isolation

The rule that a staff member may only search their own hospital's patients is enforced
in one place and cannot be bypassed from a request:

- the hospital is resolved at **login** and signed into the token;
- `middleware.ScopeFrom` is the only way a handler obtains a hospital, and it reads the
  **verified claims** — never the body, query string or a header;
- `PatientRepository.Search` takes the hospital as a **required argument**, separate
  from the filter struct, so an empty or hostile request body cannot drop it.

An integration test asserts the isolation against a real PostgreSQL instance, and a
unit test asserts the generated SQL always carries the hospital predicate.

## Development

```bash
make test              # unit tests with the race detector
make test-cover        # coverage per function and total
make test-integration  # database tests against the compose Postgres
make lint              # golangci-lint (50 linters)
make swagger           # regenerate the OpenAPI spec from the handler annotations
make check             # everything CI runs
```

## Documentation

- `/swagger/index.html` — generated from the handler annotations, executable in the browser.
