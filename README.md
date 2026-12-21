# IEEE Xplore Search MCP

An MCP server that lets MCP clients search IEEE Xplore and retrieve article metadata and available article-page content as Markdown.

The server uses the MCP Streamable HTTP transport and listens on port `8080` by default. Set `PORT` to change the listening port.

## Tools

### `search`

Search IEEE Xplore for papers using short technical keyword phrases. The tool returns concise metadata and pagination information.

Input:

```json
{
  "query": "large language model retrieval",
  "page": 1,
  "articlesPerPage": 25
}
```

`page` starts at `1`; both `page` and `articlesPerPage` are optional. The default page size is `25`.

`query` goes to IEEE Xplore as is. Space-separated words are combined with AND. It also accepts `OR`, `NOT`, parentheses, `"exact phrases"`, a trailing `*` wildcard, and field searches such as `"Document Title":SRv6`. Group `OR` in parentheses: `SRv6 AND (eBPF OR XDP)`.

Each result includes:

- `id` — IEEE Xplore document number
- `title`
- `authors`
- `publication`
- `year`
- `doi`
- `abstract`

### `get_article`

Retrieve metadata and available article-page content for a specific IEEE Xplore document.

Input:

```json
{
  "id": "1234567"
}
```

Use the `id` returned by `search`, not a DOI. The response is a Markdown document: title, metadata (ID, authors, publication, year, DOI), abstract, then the available page content.

## Run locally

Requirements: Go `1.26.2` or newer.

```sh
go run .
```

The server starts on `:8080`:

```sh
PORT=9000 go run .
```

## Build and test

```sh
go test ./...
go vet ./...
go fmt ./...
go build -o server .
```

## Authentication

The server does no authentication itself. To expose it beyond your own machine, put it behind a reverse proxy that authenticates requests. `docker:run` publishes the port on `127.0.0.1` only; set `HOST_ADDR` to change that.

`docker:run` reads `.env` when present.

## Docker

Build and run with Docker:

```sh
docker build -t ieeexplore-mcp .
docker run --rm -p 8080:8080 ieeexplore-mcp
```

The repository also provides `mise` tasks:

```sh
mise run docker:build
mise run docker:run
```

## Notes

- Requests are made directly to public IEEE Xplore endpoints using browser-like request headers.
- Article content availability depends on what IEEE Xplore exposes on the article page; this server does not bypass access controls.
- Do not commit credentials, cookies, or private access tokens.
