# Immich Auto Album (immich-aa)

Populate a configurable Immich album with a random selection of photos from around this day in prior years. The tool removes existing assets from the target album, gathers candidates by expanding day ranges until a threshold is met, and then adds a randomized subset.

![Immich Auto Album logo](assets/logo.svg)

## Features

- Picks photos from the same day-of-year across multiple years
- Expands to neighboring days until a minimum candidate threshold is reached
- Removes existing album assets before adding the new selection
- Configurable via defaults, config file, environment, and CLI flags

## Install

```bash
go build -o immich-aa main.go
```

## Usage

```bash
./immich-aa \
  --server-url http://localhost:2283/api \
  --api-key $IMMICH_API_KEY \
  --album-name "On This Day" \
  --years 3 \
  --threshold 1200 \
  --limit 200
```

By default, the base date is today. You can override with `--date MMDD` or `--date YYYY-MM-DD`.

## Configuration

Config precedence (lowest to highest): defaults < config file < environment variables < CLI flags.

Default config file location:

```
~/.config/immich-aa/config.yaml
```

Example config:

```yaml
server_url: "http://localhost:2283/api"
api_key: "your-immich-api-key"
album_name: "On This Day"
years: 2
threshold: 1000
limit: 200
page_size: 1000
```

Environment variables use the `IMMICH_AA_` prefix. Examples:

```
IMMICH_AA_SERVER_URL=http://localhost:2283/api
IMMICH_AA_API_KEY=your-immich-api-key
IMMICH_AA_ALBUM_NAME=On This Day
IMMICH_AA_YEARS=2
IMMICH_AA_THRESHOLD=1000
IMMICH_AA_LIMIT=200
IMMICH_AA_PAGE_SIZE=1000
```

## How it Works

1. Gather assets from the base date across the current year and the prior `years - 1` years.
2. If the candidate list is smaller than `threshold`, expand the search to the previous and next day, repeating until the threshold is reached.
3. Randomly choose `limit` assets from the candidate list.
4. Clear the target album and add the selected assets.

## Notes

- `server_url` should include the Immich API base path (usually `/api`).
- Search uses `takenAfter`/`takenBefore` with `type=IMAGE`.
- The Immich API key should be created from the Immich web UI.
