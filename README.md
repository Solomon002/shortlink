# shortlink

A small URL shortener written in Go. Paste a long web address, get a short one, and see how many times it has been used.

**Live demo:** https://shortlink.rumptycloud.app

The demo runs on RumptyCloud's free plan, so it sleeps when nobody has used it for a few minutes. The first request after a sleep can take about 8 seconds while it wakes up.

![shortlink screenshot](docs/screenshot.png)

## What it does

- Shortens an `http` or `https` address to a six-character code.
- Redirects the short link to the original address.
- Counts every time a short link is followed.
- Saves links in Postgres, so they survive restarts and redeploys.
- Falls back to keeping links in memory when no database is configured, which makes local development easy.

## Routes

| Method and path | What it does |
|---|---|
| `GET /` | The web page with the form |
| `POST /` | Handles the form and shows the short link |
| `POST /shorten` | Plain-text version for scripts; returns the code, for example `/AbC123` |
| `GET /{code}` | Redirects to the original address (302) and counts the click |
| `GET /stats/{code}` | Shows the code, the address and the number of clicks |

Try it from the terminal:

```sh
curl -d "url=https://example.com" https://shortlink.rumptycloud.app/shorten
curl -i https://shortlink.rumptycloud.app/AbC123
curl https://shortlink.rumptycloud.app/stats/AbC123
```

Replace `AbC123` with the code the first command prints.

## Run it on your computer

You need Go 1.27.4 or newer (see `go.mod`).

```sh
go run .
```

Open http://localhost:8080. With no database configured, links are kept in memory and disappear when you stop the program.

## Configuration

The app reads three environment variables.

| Variable | Default | What it does |
|---|---|---|
| `PORT` | `8080` | The port to listen on. Hosting platforms set this for you. |
| `DATABASE_URL` | not set | A Postgres connection string. When set, links are saved in Postgres. |
| `BASE_URL` | worked out from each request | The public address of the site, used to build short links, such as `https://shortlink.rumptycloud.app`. |

Never commit `DATABASE_URL`: it contains the database password. Set it as a secret variable on your host instead.

## Tests

```sh
go test ./...
```

The tests cover shortening, redirecting, bad input, click counting and page escaping. One test, `TestPostgresStore`, needs a real database and is skipped unless `TEST_DATABASE_URL` is set. It creates a row in the `links` table and deletes it afterwards, so use a throwaway database.

## How it works

- **Storage behind an interface.** A small `linkStore` interface has two implementations: `memoryStore` (a map protected by a mutex) and `postgresStore` (using `pgx`). The handlers don't know which one they use.
- **Safe click counting.** One `UPDATE ... RETURNING` statement adds the click and reads the address, so two visitors at the same moment are both counted.
- **A tiny migration.** On start-up the app creates the `links` table if needed and adds the `clicks` column with `ADD COLUMN IF NOT EXISTS`, so older data keeps working.
- **Basic safety.** Addresses must be `http` or `https` with a host and at most 2048 characters. Request bodies are capped at 8 KiB. `html/template` escapes everything the page prints, and a test checks it.

## Deploying on RumptyCloud

This is how the demo is deployed.

1. Create a free Postgres database with the [Rumpty CLI](https://github.com/cloverworks-hq/rumpty-cli):

   ```sh
   rumpty db create shortlink-db --engine postgres --version 17 --plan database-playground-olas-closet
   ```

2. In the Rumpty console, create a deployment from this repository: a Web Service on the Free plan, port `8080`, health check path `/`, build method Auto.
3. Give the app its database address as a secret variable, without printing it:

   ```sh
   rumpty db info shortlink-db --show-password -o json
   ```

   Take `credentials.internal_connection_string` from that output and save it as `DATABASE_URL` with `rumpty deploy env set shortlink --from-stdin`.
4. Push to `main`. Auto deploy builds and ships every push.

## Limitations and ideas

- Anyone can create links. There is no login, and no way to delete or edit a link.
- Links never expire, and you can't choose your own code.
- Bots and link-preview tools also count as clicks.
- A public link shortener can hide where a link really goes, so a real service would need abuse protection.
- Ideas: custom codes, expiry dates, a list of recent links, a copy button, and a Dockerfile.
