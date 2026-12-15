# Ryostore install counts

**Settings → Privacy → Share install counts** is off by default. With it off,
the Store makes no requests to the counter and keeps no reporting log.
Anyone can read the [public totals](https://ryoku.dev/api/ryostore/counts)
without participating. The Store shows the totals on cards and detail pages
when sharing is enabled. A missing number means there is no published total.

## What counts

One report represents a successful new whole-item installation from the
official catalogue, via Ryostore or the Ryoku desktop CLI. Supported items
are subshells, rices, Fastfetch styles and lockscreens. A desktop selected as
a whole counts even when the installer calls it the desktop part.

Updates, individual components, repairs, migrations, custom sources, package
manager apps, failures and old receipts are excluded. Reinstalling after
removal can count again. Totals measure voluntary reports. They cannot prove
a download, a unique person or a currently active installation.

## What leaves this computer

Use **View log** to see pending, sent or rejected reports. The private
JSON log lives at `$XDG_STATE_HOME/ryoku/store/install-counts/log.json`
(usually `~/.local/state/ryoku/store/install-counts/log.json`). The local
times and delivery state are for your inspection. Only the two fields
inside a pending report go into its HTTPS request body, for example

```json
{"item":"subshells/iris","event":"d12289229a4343de85cc38ae77df3534"}
```

The second value is a fresh random retry code per installation. Requests
use a fixed path and user agent. The client sends no account, device ID,
file paths, installation times, version, desktop settings or list of other
items. It refuses redirects. The report log stays on your computer. Never
attach it to a public issue.

- The installers only write locally. Each report waits a random one to six
  hours. The app tries at most one due report when open and every 15 minutes
  thereafter. A closed app waits until the next launch. No extra daemon runs.
- The Store keeps at most 128 entries. It drops entries at seven days on the
  next recording or sync. A transient error retries with the same code.
  Busy storage, outages and offline use can leave some installs uncounted.
- Turning sharing off cancels delivery and deletes the local reporting log,
  preference marker and cached totals. Reports that already reached the
  service have contributed to a combined count and cannot be withdrawn
  individually. Turning it back on starts with an empty log.
- While enabled the app reads the same public totals as everyone else, without
  sending a list of viewed items. It reuses a good response for 12 hours.

## What the service keeps

The dedicated [Worker](worker.mjs) accepts a POST of at most 256 bytes and
validates both fields against a fixed format and official item list. Its
scheduled task refreshes that list from public registries on both release
channels. Browser credentials and extra fields are rejected. The Worker
uses no analytics SDK, sign-in, shared client secret or GitHub write access.

Cloudflare handles the connection and sees network details such as the IP
address. The Worker derives a rate-limit key that changes each minute.
Worker request logging is disabled in the deployment configuration. The
[database](schema.sql) holds public catalogue IDs, a cumulative integer per
item and a separate table of one-way retry digests with the UTC day. There is
no IP column or link between the retry table and item totals. The scheduled
task removes digests after seven to eight days. The hosting provider's
[recovery window](https://developers.cloudflare.com/d1/platform/limits/)
also applies to database backups.

A GET returns counts rounded down to groups of five. Counts under five are
omitted. Rate limits reduce repeated submissions but a public, account-free
counter can still be manipulated. These figures are unsuitable for payouts
or ranking creators.

## Audit and run

- [Consent, log and queue](../internal/installcounts/log.go) and
  [transport](../internal/installcounts/sync.go)
- [Application installer](../cmd/ryostore-content/install_counts.go) and
  [desktop CLI](https://github.com/Ryoku-dev/ryoku/blob/unstable-dev/ryoku/apps/ryostore/backend/install_counts.go)
- [Settings and display](../internal/ui/installcounts.go)

Run these from the app repository with Go and Node 24 or newer. The tests
use temporary state, an HTTP test transport and in-memory SQLite.

```sh
go test ./internal/installcounts ./cmd/ryostore-content ./internal/ui
node --test counts/worker.test.mjs
```

To host a separate instance, copy `wrangler.example.jsonc` to the ignored
`wrangler.jsonc` in this directory. Choose your own route and service name,
create a dedicated D1 database, set its binding ID and select unused rate
limit namespaces. Change the fixed endpoint in both the Worker and client.
Apply `schema.sql` with Wrangler and deploy from this directory. Verify with
a GET. Use the local tests for simulated installs to keep live totals clean.
