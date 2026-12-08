# Iqro Framework (Go)

A lightweight MVC web framework for Go, built **only on `net/http` and the
standard library**. It is a Go port of the [PHP Iqro framework](../iqroframework)
and keeps the same familiar project layout, concepts, and command names.

No Gin, Chi, Echo, or ORM dependency: routing, middleware, sessions, the query
builder, migrations, validation, caching, queues, views, and the CLI all live in
`system/`.

## Features

- **Routing** — verbs, groups, named routes, `{id}` and `{id:[0-9]+}` params,
  global and per-route middleware, 404/405 handling
- **HTTP** — buffered request/response wrappers, JSON, redirects, cookies,
  typed input, JSON binding, `WantsJSON`
- **Middleware** — session, CSRF, auth, guest, panic recovery, request ID,
  logging, body parsing, CORS, security headers, HTTPS, throttling
- **Views** — `html/template` with a shared layout and helpers such as
  `url_for`, `route`, `old`, `errors`, `flash`, `auth_user`, `csrf_field`
- **ORM** — fluent query builder, records, pagination, schema builder,
  migrations with batches, and a model repository with fillable fields
- **Validation** — pipe-delimited rules, including `unique`/`exists` backed by
  the ORM, with error bags and old-input flashing
- **Auth & sessions** — cookie-backed sessions with flash data, CSRF tokens,
  bcrypt password hashing, session and token guards
- **Cache** — array, file, and Redis stores (dependency-free RESP client)
- **Storage** — local, memory, and S3-compatible disks with SigV4 signing
- **Queues** — sync, in-memory, and database queues with a worker
- **Events, mail, HTTP client, health checks** — all standard-library based
- **JSON resources** — single and collection resources with a `data` wrapper
- **CLI** — serve, migrate, seed, cache, routes, middleware, queue, key
  generation, and file generators

## Requirements

- Go 1.27 or newer

The default SQLite driver is pure Go (`modernc.org/sqlite`), so no C compiler is
required. MySQL and PostgreSQL drivers are included.

## Quick start

```bash
cp .env.example .env
go run ./cmd/iqro key:generate
go run ./cmd/iqro migrate
go run ./cmd/iqro db:seed
go run ./cmd/iqro serve
```

Open <http://127.0.0.1:8080>. The demo endpoints are:

| Method | Path             | Description                    |
| ------ | ---------------- | ------------------------------ |
| GET    | `/`              | Welcome page                   |
| GET    | `/documentation` | Framework documentation        |
| GET    | `/api`           | Example JSON response          |
| GET    | `/api/demo`      | Example resource collection    |
| GET    | `/api/demo/{id}` | Example single resource        |
| GET    | `/health`        | Liveness/readiness probes      |

Build a standalone binary with:

```bash
go build -o iqro ./cmd/iqro
./iqro serve
```

## Project layout

```
main.go                 HTTP entry point
cmd/iqro/               CLI entry point
bootstrap/              Container wiring and HTTP server
routes/                 Route registration
app/
  app.go                Shared application container
  controllers/          HTTP controllers
  models/               ORM models and auth provider
  resources/            JSON resources
  views/                html/template views
database/
  migrations/           Schema migrations
  seeds/                SQL and Go seeders
system/                 Framework packages
storage/                Logs, cache, uploads (runtime)
```

`bootstrap.New()` builds one `app.Container` shared by HTTP controllers and CLI
commands. Every subsystem is configured from the environment by
`system/config`.

## Routing

```go
container.Router.Get("/posts/{id}", showPost).NameRoute("posts.show")
container.Router.Post("/posts", createPost)

admin := container.Router.Group("/admin", middleware.Auth(container.Auth))
admin.Get("/users", listUsers)
```

Generate URLs with `container.Router.URL("posts.show", map[string]string{"id": "42"})`
or `{{url_for "posts.show" "id" "42"}}` in templates.

## Controllers

```go
type PostController struct {
    controllers.Base
}

func NewPostController(container *app.Container) PostController {
    return PostController{Base: controllers.NewBase(container)}
}

func (c PostController) Index(request *iqhttp.Request) *iqhttp.Response {
    posts, err := c.App.Users.All()
    if err != nil {
        return iqhttp.JSONError(500, "Unable to load posts")
    }
    return c.Render(request, 200, "posts/index", map[string]any{
        "title": "Posts",
        "posts": posts,
    })
}
```

`Base` provides `Render`, `JSON`, `Resource`, and `Validate`.

## Models and the query builder

```go
model := orm.NewModel(db, "users")
model.Fillable = []string{"name", "description"}

user, err := model.Create(map[string]any{"name": "Ada"})

users, err := model.Where("name", "like", "%a%").
    OrderBy("id", "desc").
    Limit(10).
    Get()

page, err := model.Paginate(1, 15)
```

Queries return `orm.Records` (`[]orm.Record`), where a record is a
`map[string]any` with typed accessors such as `record.Int("id")` and
`record.String("name")`. Placeholders and identifier quoting are generated for
the active driver, so the same code runs on SQLite, MySQL, and PostgreSQL.

## SQL injection and mass assignment

You do not need GORM for safety, but you do need to respect the boundaries of
the query builder.

**Values are always bound.** Filters, `IN` lists, `BETWEEN`, `HAVING`, inserts,
updates, and increments pass their values as driver placeholders (`?` or `$1`).
A value such as `' OR '1'='1` is stored and compared as data, never executed.

```go
db.Table("users").Where("email", input)          // bound
db.Table("users").Where("id", "in", ids)         // bound
db.Table("users").WhereRaw("score > ?", minimum) // bound
```

**Operators are whitelisted.** `Where`, `Having`, `Join`, and `LeftJoin` accept
only comparison operators such as `=`, `!=`, `<`, `<=`, `LIKE`, `IN`, and
`BETWEEN`. Unknown operators fall back to `=`, so a filter operator coming from
a query string cannot inject SQL. `OrderBy` only accepts `asc`/`desc`; anything
else becomes `ASC`.

**Identifiers are quoted.** Table and column names are quoted per driver, and
dotted names are quoted segment by segment (`users.id` becomes
`"users"."id"`). Expressions containing `(` or `*` are passed through so
aggregates such as `COUNT(*)` work — treat those strings, and `WhereRaw`
conditions, as trusted code, never as user input.

```go
// Dangerous: user input used directly as an identifier.
query.OrderBy(request.Input("sort"), request.Input("direction"))

// Safe: validate against an allowlist first.
sort := "created_at"
if request.Input("sort") == "name" {
    sort = "name"
}
query.OrderBy(sort, "asc")
```

**Mass assignment is opt-in through `Fillable`.** Set `Fillable` (or `Guarded`)
on every model that accepts request data so a client cannot set columns such as
`is_admin`. When both slices are empty the model accepts every key, which is
convenient for trusted seeds but unsafe for HTTP input.

`WhereRaw`, `DB.Exec`, and schema expressions are escape hatches for trusted
SQL. Keep user data in their bindings.

## Migrations and seeds

Migrations register themselves from `init`:

```go
func init() {
    Register(orm.Migration{
        Name: "2026_01_01_000003_create_posts_table",
        Up: func(schema *orm.Schema) error {
            return schema.Create("posts", func(table *orm.Blueprint) {
                table.ID()
                table.String("title", 200)
                table.Text("body").Nullable()
            })
        },
        Down: func(schema *orm.Schema) error {
            return schema.DropIfExists("posts")
        },
    })
}
```

```bash
./iqro migrate
./iqro migrate:rollback --step=1
./iqro migrate:status
./iqro db:seed
./iqro db:seed --class=UserSeeder
```

## Validation

```go
data, err := c.Validate(request, map[string]string{
    "name":  "required|min:2|max:100",
    "email": "required|email|unique:users,email",
})
if err != nil {
    if invalid, ok := err.(*validation.ValidationError); ok {
        return iqhttp.JSONValidationError(invalid.Errors)
    }
    return iqhttp.JSONError(422, err.Error())
}
```

HTML requests get old input and errors flashed into the session automatically.

## Configuration

| Key                 | Default                     | Purpose                              |
| ------------------- | --------------------------- | ------------------------------------ |
| `APP_ENV`           | `production`                | Environment name                     |
| `APP_DEBUG`         | `false`                     | Detailed errors and health details   |
| `APP_URL`           | `http://127.0.0.1:8080`     | Absolute URL generation              |
| `APP_PORT` / `PORT` | `8080`                      | HTTP listen port                     |
| `APP_KEY`           | empty                       | Encryption and signing key           |
| `DB_CONNECTION`     | `sqlite`                    | `sqlite`, `mysql`, or `pgsql`        |
| `DB_PATH`           | `database/database.sqlite`  | SQLite file                          |
| `CACHE_DRIVER`      | `file`                      | `file`, `redis`, or `array`          |
| `STORAGE_DISK`      | `local`                     | `local`, `s3`, or `memory`           |
| `QUEUE_CONNECTION`  | `sync`                      | `sync`, `database`, or `array`       |
| `SESSION_LIFETIME`  | `120`                       | Session minutes                      |

## CLI

| Command                        | Description                          |
| ------------------------------ | ------------------------------------ |
| `iqro serve`                   | Start the HTTP server                |
| `iqro migrate`                 | Run pending migrations               |
| `iqro migrate:rollback`        | Roll back the last batch             |
| `iqro migrate:reset`           | Roll back everything                 |
| `iqro migrate:fresh`           | Drop all tables and migrate          |
| `iqro migrate:status`          | Show migration state                 |
| `iqro db:seed`                 | Run seeders                          |
| `iqro cache:clear`             | Flush the cache                      |
| `iqro cache:forget <key>`      | Remove one cache key                 |
| `iqro route:list`              | List registered routes               |
| `iqro middleware:list`         | List built-in middleware             |
| `iqro queue:work`              | Process queued jobs                  |
| `iqro key:generate`            | Create and store an `APP_KEY`        |
| `iqro make:controller Name`    | Generate a controller                |
| `iqro make:model Name`         | Generate a model                     |
| `iqro make:migration name`     | Generate a migration                 |
| `iqro make:middleware Name`    | Generate middleware                  |
| `iqro test`                    | Run the Go test suite                |

## Health checks

`GET /health` runs every registered probe and returns `200` when all pass or
`503` otherwise. The response is JSON with `status` and per-check results, and
`Cache-Control: no-store`. Probe error details are only included when
`APP_DEBUG=true`. The route is registered outside the web and API middleware
stacks so it keeps working when those layers are unhealthy.

## Testing

```bash
go test ./...
```

The router implements `http.Handler`, so handlers can be exercised with
`net/http/httptest` without starting a server.

## License

MIT
