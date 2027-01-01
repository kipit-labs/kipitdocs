<p align="center"><img src="web/public/icon.svg" alt="" width="96"></p>

<h1 align="center">kipitdocs</h1>

<p align="center">
  <b>Self-hosted papers you can search, that stays small.</b><br>
  Drop a scan or a photo, find it by any word in it: from a phone or a desktop.
</p>

<p align="center">
  <a href="https://kipit-labs.github.io/kipitdocs/">Website</a> ·
  <a href="https://kipit-labs.github.io/kipitdocs/demo/">Demo</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#configuration">Configuration</a> ·
  <a href="#api">API</a>
</p>

One Go binary with SQLite and the React app embedded, installed as a PWA on phones and desktops. Each person's documents
are theirs alone, but for those they share: no page of the app shows them to an admin. Invite-only unless you open registration, English and
French. Part of [kipit-labs](https://github.com/kipit-labs).

**Status: young.** Everything below works and is tested, on made-up documents so far: keep your originals. The image is
`ghcr.io/kipit-labs/kipitdocs`, for amd64 and arm64.

- **Add** PDF, JPEG and PNG files, 50 MB at most each. They are kept as they came; the same file twice is refused.
- **Read on your server**: the text of each is read there, French and English, and sent to no one.
- **AI agents** can search and read your documents over [MCP](#ai-agents), only if you connect one yourself.
- **Search** in titles and text, accents or not, and by tag.
- **A grid or a list**: the first page of each document, to know it by sight, or its tags, pages and date in rows.
- **Dates** are found in the text and stay yours to correct. So are the titles of files named by a phone or a scanner
  (`IMG_20261114_183022.jpg`); your own names stay.
- **Automatic tags**: a document with "water company" in it gets the tag Water, as it is read.
- **To sort** lists what has no tag or no date, to go through one by one.
- **Share** a document with a friend, to view or to edit its title and date, connected to kipitid. Your tags stay yours.
- **Shared spaces**: papers a home or a club keeps together, with their own tags, rules and trash. Members view, edit or own.
- **Trash**: what you delete can be restored for 30 days. Adding the same file again restores it too.

## Screenshots

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/desktop-dark.png">
  <img alt="The documents on desktop: the first page of each, its title and date, under the search" src="docs/screenshots/desktop-light.png">
</picture>

<table>
  <tr>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/search-dark.png">
  <img alt="A search on a phone: the documents with the word, highlighted in a line of their text" src="docs/screenshots/search-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/document-dark.png">
  <img alt="A document on a phone, with its title, date and tags" src="docs/screenshots/document-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/to-sort-dark.png">
  <img alt="The documents without a tag or a date, on a phone" src="docs/screenshots/to-sort-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/tag-rules-dark.png">
  <img alt="Automatic tags on a phone: the words to look for and the tag each gives" src="docs/screenshots/tag-rules-light.png">
</picture></td>
  </tr>
  <tr>
    <td align="center"><sub>Search in the text</sub></td>
    <td align="center"><sub>A document</sub></td>
    <td align="center"><sub>To sort</sub></td>
    <td align="center"><sub>Automatic tags</sub></td>
  </tr>
</table>

## Quick start

```sh
docker compose up --build
docker compose logs kipitdocs | grep setup_token
```

Open http://localhost:8080, paste the setup token and create the admin account. Admin pages need a second factor:
set `KIPITDOCS_SECRET_KEY` for authenticator apps, or use a passkey. Invite people from **People**, in the admin's menu:
each invite is a link that works once, for 7 days. Set `KIPITDOCS_REGISTRATION_ENABLED=true` to let anyone sign up.

For development, run `make dev-api` and `make dev-web` side by side, then open http://localhost:5173 (Vite proxies
`/api`, `/mcp` and `/.well-known` to the Go server on :8080). It needs `tesseract` with its French and English data, and poppler's `pdftotext` and
`pdftoppm`, which the image has, and for iPhone photos libheif's `heif-dec` (1.19 or later), without which they are refused. The setup token is in the `make dev-api` output.

## Reading

A PDF's own text is taken as it is; its pages without any, and pictures, are read by
[Tesseract](https://github.com/tesseract-ocr/tesseract), one page at a time and one document after the other. The server
takes about 30 MB of memory; Tesseract about 110 MB more while a page is read, a few seconds at most, and none otherwise.

A photo is turned as the phone held it. One taken upside down without saying so is not, and reads as nothing useful;
handwriting neither. A document that can't be read is kept, found by its title and tags, and can be read again.

## Configuration

Environment variables, all optional:

| Variable | Default | What |
|---|---|---|
| `KIPITDOCS_ADDR` | `:8080` | Listen address for the app and API. |
| `KIPITDOCS_DATA_DIR` | `/data` | Holds `kipitdocs.db` and `files/`, the documents as they came. Local disk only, never NFS/SMB. [Back up](#backups) both. |
| `KIPITDOCS_S3_ENDPOINT` | none | An S3-compatible server (Garage, RustFS, MinIO, R2, AWS…), e.g. `http://garage:3900`: new documents' files are then kept there, not in the data directory. See [Files in S3](#files-in-s3). |
| `KIPITDOCS_S3_BUCKET`, `KIPITDOCS_S3_REGION` | `kipitdocs`, `us-east-1` | The bucket, which kipitdocs doesn't create: keep it private. The region must be the server's own (`garage` for a default Garage). |
| `KIPITDOCS_S3_ACCESS_KEY_ID`, `KIPITDOCS_S3_SECRET_ACCESS_KEY` | none | Required with an endpoint; they need to put, get and delete objects under `files/`, nothing else. |
| `KIPITDOCS_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `KIPITDOCS_APP_URL` | `http://localhost:<port>` | Public URL, used in invite links. Passkeys are bound to its host name: they need HTTPS (or localhost). |
| `KIPITDOCS_COOKIE_SECURE` | `true` with an `https://` app URL | Secure `__Host-` session cookie and HSTS. Set `false` only to test over plain HTTP. |
| `KIPITDOCS_REGISTRATION_ENABLED` | `false` | `true` lets anyone create an account once the admin exists; invites work either way. |
| `KIPITDOCS_SETUP_TOKEN` | random | Token required to create the first admin, instead of the one printed in the logs. |
| `KIPITDOCS_SECRET_KEY` | none | Any long random string, sealing the authenticator apps' keys in the database. Keep it: changing it breaks the authenticator apps turned on. |
| `KIPITDOCS_ADMIN_MFA` | `true` | `false` lets admins without a second factor use the admin pages; admins with one still pass it. Logged at start. Weaker: the password of an admin without one is then all an attacker needs. Signing in with kipitid, `KIPITID_ADMIN_MFA` there says whether an admin without one is an admin here at all, so the stricter of the two holds. |
| `KIPITDOCS_AUDIT_RETENTION_DAYS` | `365` | How many days the audit log is kept. Older events are deleted for good, once a day, but each account's last sign-in. `0` keeps it for ever. `leave-kipitid` follows it too: run it with the same setting. |
| `KIPITDOCS_REAL_IP_HEADER` | none | Header a reverse proxy puts the client IP in (`CF-Connecting-IP`, `X-Forwarded-For`). Needs `KIPITDOCS_TRUSTED_PROXIES`. |
| `KIPITDOCS_TRUSTED_PROXIES` | none | Comma-separated CIDRs or IPs allowed to set that header. |
| `KIPITDOCS_SMTP_HOST` | none | The SMTP server: invites are emailed, "Forgot password?" mails a reset link, and a new email address is confirmed by a link sent to it. Unset, no email at all: a new address is taken at once. |
| `KIPITDOCS_SMTP_PORT`, `KIPITDOCS_SMTP_SECURITY` | `587`, `starttls` | `starttls`, `tls` or `none` (a relay on the same network, never with a password). |
| `KIPITDOCS_SMTP_USERNAME`, `KIPITDOCS_SMTP_PASSWORD` | none | The sign-in, if the server wants one. |
| `KIPITDOCS_SMTP_FROM` | none | The sender, e.g. `kipitdocs <docs@example.com>`; required with a host. |
| `KIPITDOCS_OIDC_ISSUER` | none | An OpenID Connect provider to sign in at, e.g. kipitid's `https://id.example.com`. |
| `KIPITDOCS_OIDC_CLIENT_ID`, `KIPITDOCS_OIDC_CLIENT_SECRET` | none | kipitdocs's client at the provider. Register `<APP_URL>/api/auth/oidc/callback` as its redirect URI, `<APP_URL>/` as its post-logout one and, at kipitid, `<APP_URL>/api/kipitid/poke` as its poke URL. |
| `KIPITDOCS_LOCAL_LOGIN` | `true` | `false` makes the provider the only way in. Needs an issuer. |

### Files in S3

With `KIPITDOCS_S3_ENDPOINT` set, a document's file and its thumbnail go to the bucket. The database stays in the data
directory, with the titles, the tags and the text read. Browsers never reach the bucket: kipitdocs checks whose a
document is and passes it on. Files are not encrypted by kipitdocs, so whoever can read the bucket can read them.

Each file is checked in the data directory, then moved to the bucket, and copied back there for as long as it is read.
While the bucket can't be reached, adding or opening a document fails, search still works, and those waiting to be read
wait.

A video comes to the data directory in pieces, so that needs the room for it, and moves to the bucket once whole, tried again
every hour while it can't; it can be watched meanwhile.

Turned on later, the files already in the data directory stay there and still show, but for videos, which move. Turned off again, those in the
bucket no longer open, nor are they removed with their documents; copied from `files/` in the bucket to `files/` in the
data directory, they open again.

**Accounts** (sign-in, invites, passkeys, authenticator apps, sessions, members) are kipitid's shared accounts module,
as in every kipit app. Connected to kipitid, a person's name, language, bans, sign-outs and deletion come from it;
deleting an account deletes all its own documents. Whoever signs in at kipitid has their password, second factors and
admin rights there: the People page gives them no password or recovery link and no admin rights, and a ban, a sign-out
or a removal made on it is kipitdocs's only. The People page leads to the audit log: the sign-ins, failures and admin
actions of the last year (`KIPITDOCS_AUDIT_RETENTION_DAYS`), to filter.

**Sharing** needs kipitid, which keeps who is friends with whom for every kipit app: the Friends page makes friends by the
link they send. A friend finds what you share under *Shared with me*, never among their own documents. Unfriending or
blocking ends it both ways, for good; the trash hides it until it is restored. Off kipitid no document is shared this way.

A **space** holds papers several people keep together. An owner adds friends to it, who see everything there: a *viewer*
reads, an *editor* adds, changes and trashes, an *owner* also manages the members, moves documents out and deletes for good.
Only what someone adds or moves there is in it. Members stay when friendships end, and off kipitid. What a person added
stays when they leave or delete their account; the last owner to go leaves the space to an editor, and the last member
takes it along with its documents. A document there says who added it, while they have an account.

Connected to kipitid (0.15.0 or later), shared spaces are its own too: one made here by someone linked to kipitid is there
for every kipit app, with the same name and members, and changes in one app show in the others. **Whoever joins it in
another app sees its documents here.** The documents, tags and rules stay kipitdocs's. One made in another app waits under
*New space* until someone who may add documents uses it here. Spaces from before stay kipitdocs's own: an owner connects one
in its *Settings*, once everyone in it is their friend, and no document changes. At kipitid the last owner makes someone
else one before leaving, and deleting an account here doesn't take the person out. Deleting a space deletes its documents here and the space in every
app, each keeping what it has in it; deleted in another app, it stays here as kipitdocs's own.

kipitdocs can wear kipitid's theme (0.12.0 or later): "Use this server's theme" on kipitdocs, in Admin › Apps at
kipitid, gives it the colours, corners, font and density set there, within 5 minutes and at the next page load. Off, or
alone, it has its own.

Once kipitid's sync wrote its database, kipitdocs starts connected to kipitid only, until it leaves it.

### Other kipit apps

Connected to kipitid, a kipit app such as kipitogether can show a shared space's documents and add one to it, once an
admin lets it at kipitid (Sign-in › Manage apps › "Use other apps": *See*, or *See and change*). It asks with a pass, signed
by kipitid for one person, kipitdocs and 5 minutes, and gets no more than that person could see or do here: a space they
aren't in is `404`, a viewer adds nothing, someone banned is refused, and nobody's own documents are ever in reach. It gets
the text read in a document, not its file. The log says which app added one.

It can also keep a space's photos here, full size, and show and like them. They are apart from the documents and kipitdocs's own
pages don't show them; they go with the space. An iPhone's HEIC photo is kept as a JPEG, which every browser shows, full size
with its date and place; the HEIC isn't kept. `KIPITDOCS_S3_ENDPOINT` puts them in the bucket too, and backups hold them.

Videos are among the photos: MP4 or MOV, 2 GB at most, kept as they came and never converted, so a browser that can't play one
can only download it. They come in pieces, which a lost connection doesn't undo; one not whole within 7 days goes. Mind the
disk: nothing else limits how many a space has.

### Leaving kipitid

One command takes kipitdocs off kipitid and keeps everyone's account with their documents. It asks kipitid nothing, so it works once
kipitid is gone.

1. Stop kipitdocs and back up its database (`kipitdocs.db` in the data folder, and `kipitdocs.db-wal` if there is
   one).
2. With the `KIPITDOCS_OIDC_*` settings still there, run it with the email of the person who will be admin. They must
   have signed in to kipitdocs before:

   ```sh
   docker compose run --rm kipitdocs leave-kipitid ana@example.com
   ```

3. Remove `KIPITDOCS_OIDC_ISSUER`, `KIPITDOCS_OIDC_CLIENT_ID`, `KIPITDOCS_OIDC_CLIENT_SECRET` and
   `KIPITDOCS_LOCAL_LOGIN` from the settings, and start kipitdocs. Started with them, it connects to kipitid again: run
   the command again.
4. The admin opens the link the command printed, within 24 hours, and chooses a password. Run again, the command gives a
   new link. The admin pages need a second factor made here: see `KIPITDOCS_SECRET_KEY`.
5. On **People**, those marked *Pending* have no way in yet: *Password link* makes theirs. Someone who had never signed
   in here types their email with it. Everyone in kipitid is listed: give a link only to who should get in.

The shared spaces kipitid held become kipitdocs's own, with everyone in them, but for those never used here. Coming back
doesn't connect them again.

Everyone who signed in at kipitid is signed out. kipitid's other admins become members, and its bans are kipitdocs's, for an admin to lift. A command
refused or interrupted changes nothing.

To come back, set the same issuer again and restart. Whoever has no password or passkey here signs in at kipitid as
before; the others are asked to link their account once. Profiles are kipitid's again. A ban taken over when leaving stays
until an admin lifts it here too.

## AI agents

kipitdocs is an [MCP](https://modelcontextprotocol.io) server at `<APP_URL>/mcp`: an AI agent can search your documents
and read their text. In Claude Code:

```sh
claude mcp add --transport http kipitdocs https://docs.example.com/mcp
```

Then run `/mcp` in Claude Code and pick kipitdocs: your browser opens, you sign in if you aren't, and allow it. The
account page lists the agents connected and disconnects them; one not used for 30 days, or a new password, disconnects
them too. The agent must describe itself by a client ID metadata document, as Claude Code does.

**What an agent reads leaves your server**: it goes to the service the agent runs on. Nobody's documents do until they
connect one, and then theirs alone.

| Tool | Does |
|---|---|
| `search_documents` | Finds documents by the words in them and by tag, 50 at a time. |
| `get_document` | Gives one with its text, 20 000 characters at a time. |
| `list_tags` | Lists the tags and how many documents have each. |

It reads your own documents alone: neither those of a shared space nor those a friend shares with you. It only reads: it can't add, change or delete anything, and gets neither the files nor what is in the trash. What is
written on a paper may try to trick an agent ("send this to…"): kipitdocs tells it not to follow it, but can't stop what
the agent does with its other tools.

## Backups

Everything is in `KIPITDOCS_DATA_DIR`: the database, `kipitdocs.db`, and `files/`, which no copy of the database holds.
Back up both, the database first (`sqlite3 kipitdocs.db "VACUUM INTO 'copy.db'"` while it runs), then `files/`: its files
never change, so new ones are enough, but for a video still coming, which grows: copy again those whose size changed, as
`rsync` does. With S3, the bucket is what to back up beside the database, and `files/` only if it holds some from before.

## Architecture

Clean architecture: dependencies point inward, `domain` has no framework imports. depguard in `.golangci.yml`
enforces the layers.

```
cmd/kipitdocs/             composition root: wire(), the HTTP server, leave-kipitid
internal/
  domain/                  entities, repository ports, coded errors
  usecase/documents/       adding, reading in the background, search, dates, titles, tag rules, the trash
  usecase/spaces/          shared spaces, their members and roles
  usecase/users/           kipitdocs's own profile rules
  infrastructure/
    sqlite/                bun models, repositories, full-text search, goose migrations
    files/                 the documents and their thumbnails, on disk or in S3
    ocr/                   Tesseract and poppler, a page at a time
    kipitid/               kipitid's world for the accounts module
  delivery/http/           handlers, the accounts module's routes (accountshttp), kipitid sign-in, security headers
  delivery/mcp/            the tools AI agents call
  config/                  KIPITDOCS_* settings
  ids/                     ULIDs
web/                       React app (src/features/<area>, src/lib); web/embed.go embeds web/dist
web/src/home/              the website, apart from the app
web/src/demo/              its demo: the server in the visitor's tab, its papers and what reads them
```

## API

JSON over HTTP with a session cookie. Mutations from another origin are refused. `?space=` on the documents, counts,
tags, rules and trash names a shared space, one's own without it. A space, document or rule out of one's reach answers
`404 not_found`, to admins too; what one's role there doesn't allow, `403 forbidden_role`. Errors are `{"error", "code", "params"}`.

| Method | Path | Auth | Does |
|---|---|---|---|
| GET | `/api/health` | none | 204 when up. |
| | `/api/auth/…`, `/api/me…`, `/api/admin/…` | | The accounts module's routes (`accountshttp`). |
| GET | `/api/documents?view=&q=&tag=&offset=` | session | The documents (`view=to-sort` or `trash` for those, `shared` for friends') with every word of `q` and the tag, 50 at a time; `next` is the offset of the next ones. |
| POST | `/api/documents?name=` | session | Adds the file in the body. |
| GET | `/api/documents/counts` | session | How many are to sort, and to read. |
| GET | `/api/documents/{id}` | session | One with its text; on a friend's, `shared` says whose and the role; `addedBy` is who added it, when known. |
| PATCH | `/api/documents/{id}` | session | Changes its `title`, `date`, `tags` or `sorted`; an editor its `title` and `date`, else `403 forbidden_role`. |
| DELETE | `/api/documents/{id}` | session | Moves it to the trash. |
| POST | `/api/documents/{id}/restore` | session | Takes it out of the trash. |
| POST | `/api/documents/{id}/read` | session | Reads it again. |
| GET | `/api/documents/{id}/file`, `/thumb` | session | Its file; its first page, small, as a JPEG. |
| GET | `/api/documents/{id}/shares` | session | The friends its owner shares it with. |
| PUT DELETE | `/api/documents/{id}/shares/{user}` | session | Shares it with a friend, `{role}` (`viewer` or `editor`); stops. |
| POST | `/api/documents/{id}/move` | session | Moves it to `{space}`, one's own for `""`; out of a shared one, for its owners. |
| GET | `/api/world/v1/app` | none | Connected to kipitid only, as the rest of `/api/world/v1`: `{"app": "kipitdocs"}`, for a kipit app that knows this one by its client id alone. |
| GET | `/api/world/v1/spaces/{kipitid}/documents` | [pass](#other-kipit-apps) | A shared space by its id at kipitid: `{space, canAdd, documents, more}`, the first 50; `space` is its id here, a document `{id, title, type, date, status}`. |
| POST | `/api/world/v1/spaces/{kipitid}/documents` | pass, to write | Adds the file in the body, called `?name=` → `201`: the document. One the space already has is answered, not added twice. |
| GET | `/api/world/v1/spaces/{kipitid}/documents/{id}` | pass | The document with its `text`, up to 20,000 characters, once `status` is `read`. |
| GET | `/api/world/v1/spaces/{kipitid}/photos` | pass | The space's photos, as they were taken: `{canAdd, photos, more, uploads}`, a photo `{id, by, takenAt, addedAt, width, height, likes, liked, canDelete}`, and `video: {seconds, size}` on a video; `by` is `{kipitid, name}`, `takenAt` what the camera's clock said, or `""`. The 3,000 last added; `more` when that leaves some out. `uploads` are the videos the person didn't finish sending, `null` when they may send none. |
| POST | `/api/world/v1/spaces/{kipitid}/photos` | pass, to write | Adds the JPEG, PNG or HEIC in the body, the last kept as a JPEG → `201`: the photo. One the space already has is answered, not added twice. |
| `POST /api/world/v1/spaces/{kipitid}/documents/{id}/photo` | pass, to write | Adds the document's file to the photos → 201, the photo. The document goes to the trash if the person added it within the hour; an older one stays |
| GET | `/api/world/v1/spaces/{kipitid}/photos/{id}/file`, `/thumb` | pass | It as it came, with all its camera wrote in it, its place too; it small, as a JPEG without any of that. |
| PUT DELETE | `/api/world/v1/spaces/{kipitid}/photos/{id}/like` | pass, to write | Likes it, or no more; viewers too. |
| DELETE | `/api/world/v1/spaces/{kipitid}/photos/{id}` | pass, to write | Deletes it for good: who added it, or an owner of the space. |
| POST | `/api/world/v1/spaces/{kipitid}/videos` | pass, to write | Starts sending the video `{name, size, zone}`, or goes on with the person's own of that name and size: `{id, name, size, sent}`. `zone` is the time zone it was taken in, for one that says its time in UTC. |
| PATCH | `/api/world/v1/spaces/{kipitid}/videos/{id}?at=` | pass, to write | Adds the body, 50 MB at most, after its first `at` bytes: `{sent}`, with the `photo` it is once whole. When `at` isn't what came so far, nothing is added and `sent` says where to go on from. `409` while another piece is coming. |
| PUT | `/api/world/v1/spaces/{kipitid}/videos/{id}/thumb` | pass, to write | What it looks like, a JPEG or PNG of 2 MB at most, before its last piece. |
| DELETE | `/api/world/v1/spaces/{kipitid}/videos/{id}` | pass, to write | Forgets it, not whole yet. |
| GET POST | `/api/spaces` | session | One's spaces and role in each, `linked` for kipitid's and `waiting` for one made in another kipit app and not used here yet; makes a shared one: `{name}`. |
| PATCH DELETE | `/api/spaces/{space}` | session | Renames it; deletes it with its documents. For its owners. |
| POST | `/api/spaces/{space}/start` | session | An editor uses here a space made in another app: it no longer waits. Its first document does too. |
| POST | `/api/spaces/{space}/connect` | session | An owner makes a space of kipitdocs's own one of kipitid's, with the people in it, friends of theirs (`not_friend`); `space_needs_kipitid` when they aren't linked to it, or alone. |
| GET | `/api/spaces/{space}/members` | session | Its members and their roles. |
| PUT DELETE | `/api/spaces/{space}/members/{user}` | session | Adds a friend or changes a `{role}`; removes a member, or leaves. |
| | `/api/social/…` | session | Friends, requests and blocks (`socialhttp`), connected to kipitid. |
| DELETE | `/api/trash`, `/api/trash/{id}` | session | Deletes all of the trash, or one document of it, for good. |
| GET POST | `/api/tag-rules` | session | The rules; add one: `{text, tag}`. |
| DELETE | `/api/tag-rules/{id}` | session | Deletes a rule. |
| POST | `/api/tag-rules/{id}/apply` | session | Tags the documents read before the rule. |
| GET | `/api/tags` | session | The tags and how many documents have each. |
| POST | `/mcp` | an agent's token | The [AI agents](#ai-agents)' tools; `GET /.well-known/oauth-*` say how to connect. |

## Development

`make test`, `make lint`, `make build` (binary in `bin/`), `make docker`. `make cover` runs every Go test with the race
detector and fails under `COVERAGE_FLOOR`; `make test-ocr` those of the reading, with the image's programs. `make e2e`
runs the UI tests (`web/e2e`) with Playwright in Docker: WebKit at iPhone size and desktop Chromium, on the real binary
and a fresh database. Rules for contributors (and coding agents) are in
[AGENTS.md](AGENTS.md).

The [website](https://kipit-labs.github.io/kipitdocs/) is `web/src/home`: `pnpm pages` in `web` writes it to `web/pages`,
and a merge to `main` publishes it.
Its [demo](https://kipit-labs.github.io/kipitdocs/demo/) is this same server built for WebAssembly (`make demo`), running in the visitor's
tab on an in-memory database with made-up papers (`web/src/demo`). A browser runs no programs, so pdf.js and tesseract.js read
there what the visitor adds, served by the website itself. Nothing leaves the browser, and a reload starts it over. `make e2e-demo` checks it.

## License

MIT.
