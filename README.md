# Izba

A self-hosted wine cellar for your phone. *Izba* (изба) is Bulgarian for a wine cellar.

- **Add a wine by photographing its label.** An AI model reads the front and back
  labels and fills in the form: name, winery, grapes, region, pairings and more.
- **See where your wines come from** on a map, with EU wine regions (PDO) and wineries.
- **Know where every bottle is.** Draw your racks, put bottles in their slots, move
  them, mark them drunk, and filter by type, country, food pairing, age or taste.

One Go binary and one SQLite file. Runs on a home server with Docker.

<p align="center">
  <img src="docs/phone-home.png" width="250" alt="The start page: Map, Cellar and Add wine">
  <img src="docs/phone-map.png" width="250" alt="The map with a pin for each wine and the wine list">
  <img src="docs/phone-cellar-selected.png" width="250" alt="A rack with a bottle picked, showing its wine and actions">
</p>

> **No login.** Anyone who can reach the app can read and change your cellar. Keep it
> on your home network or behind a VPN, and never expose it to the internet.

## Run it

```sh
git clone https://github.com/KaloyanTanev/izba && cd izba
cp .env.example .env    # add AI_API_KEY to turn on label scanning
docker compose up -d    # http://<server>:8080
```

Your cellar lives in `./data`. On Linux, make it writable by the container user first:
`mkdir -p data && sudo chown 65532:65532 data`.

## Settings

All optional, in `.env` (see [`.env.example`](.env.example)):

| Variable | Default | |
| --- | --- | --- |
| `CELLAR_NAME` | `Izba` | Name shown in the app, e.g. `Ana's Cellar`. |
| `AI_API_KEY` | | Anthropic API key. Without it, label scanning is off. |
| `AI_MODEL` | `claude-sonnet-5-5` | Model that reads the labels. |
| `PORT` | `8080` | Host port. |
| `ALLOWED_HOSTS` | | Extra host names to answer to (see below). |
| `GEOCODER_URL` | `https://nominatim.openstreetmap.org` | Finds winery addresses on the map. Empty turns it off. |
| `MAP_STYLE_URL` | `https://tiles.openfreemap.org/styles/liberty` | Map style. |

The app answers only to `localhost`, private network addresses and `*.local` names, and
refuses other host names to block DNS-rebinding attacks. If you reach it by another name,
list that name in `ALLOWED_HOSTS`.

## HTTPS for the label camera

Browsers open the camera only on a secure address. Over plain `http://`, Add wine offers
picking photos from the phone instead. To use the camera, put the app behind an HTTPS
reverse proxy (Caddy, Traefik, nginx…) and list the proxy's host name in `ALLOWED_HOSTS`.

## Backup

Everything is in `data/`: `cellar.db` and `photos/`. Copy the folder while the app is
stopped, or take a consistent copy while it runs:

```sh
sqlite3 data/cellar.db ".backup backup.db" && cp -r data/photos backup-photos
```

## Development

Needs Go 1.27 and Node 22.

```sh
npm ci           # front-end packages, once
make run         # bundles web/ and serves on :8080
make check       # generate, bundle, go vet, go test, biome
make e2e         # Playwright browser tests (npx playwright install chromium webkit, once)
```

Pages are [templ](https://templ.guide) templates; queries are SQL turned into Go by
[sqlc](https://sqlc.dev) (`make generate` after changing either). `web/ts` and `web/css`
are bundled by esbuild into the binary. `serve --fake-scan` answers every scan with the
same wine, so you can work on the app without an API key.

## Credits

Izba was inspired by [wine-cellar](https://github.com/the-broke-sommeliers/wine-cellar).
EU wine regions: Candiago et al. 2022, *Geographical indications of EU wines* (CC0).
Maps: [OpenFreeMap](https://openfreemap.org), © [OpenStreetMap](https://www.openstreetmap.org/copyright)
contributors. Geocoding: [Nominatim](https://nominatim.org).

## License

[AGPL-3.0](LICENSE). If you run a modified version for other people, the AGPL asks you to
share its source with them.
