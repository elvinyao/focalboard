# Deploy Focalboard with Docker

## Docker

The Dockerfile gives a quick and easy way to build the latest Focalboard server and deploy it locally. In the example below,
the Focalboard database and files will be persisted in a named volumed called `fbdata`.

From the Focalboard project root directory:

```bash
docker build --build-arg BUILD_HASH="$(git rev-parse HEAD)" -f docker/Dockerfile -t focalboard .
docker run --rm -it -v "fbdata:/opt/focalboard/data" -p 127.0.0.1:8000:8000 focalboard
```

Open [localhost:8000](http://localhost:8000). Reuse the same volume when replacing the container.

The server limits each decompressed archive entry to 70 MiB. To set a limit on the whole multipart upload as well, set `maxfilesize` (bytes) in `docker/server_config.json` before building. A smaller positive value also lowers the per-entry limit for uploaded archives, but not for bundled templates.

## Optional standalone sign-in

Keep `authMode` set to `native`. OIDC and LDAP are independently disabled by default
and unavailable in plugin or single-user mode. Serve the site over HTTPS and set
`FOCALBOARD_SERVERROOT` to its public URL, including any path prefix.
Use runtime environment variables (or the corresponding camelCase config keys).
Supply secrets through your deployment's secret manager, not in the image or repository.

| Environment variable | Example / requirement |
| --- | --- |
| `FOCALBOARD_SERVERROOT` | `https://boards.example.org` |
| `FOCALBOARD_OIDCENABLED` | `true` |
| `FOCALBOARD_OIDCISSUER` | `https://sso.example.org/realms/company` (issuer, not discovery document) |
| `FOCALBOARD_OIDCCLIENTID` | `focalboard` |
| `FOCALBOARD_OIDCCLIENTSECRET` | Confidential client secret |
| `FOCALBOARD_LDAPENABLED` | `true` |
| `FOCALBOARD_LDAPURL` | `ldaps://directory.example.org:636` |
| `FOCALBOARD_LDAPBASEDN` | `ou=People,dc=example,dc=org` |
| `FOCALBOARD_LDAPBINDDN` | `cn=readonly,dc=example,dc=org` (search-only service account) |
| `FOCALBOARD_LDAPBINDPASSWORD` | Service account password |
| `FOCALBOARD_LDAPUSERNAMEATTRIBUTE` | `uid` (default); Active Directory: `sAMAccountName` |
| `FOCALBOARD_LDAPEMAILATTRIBUTE` | `mail` (default); use an administrator-controlled, single-valued address |
| `FOCALBOARD_LDAPIDATTRIBUTE` | `entryUUID` (default); Active Directory: `objectGUID`. Must be stable, unique and never reused. |

Register the exact OIDC redirect URI `https://boards.example.org/login/oidc`
(include the site path prefix if present). Enable authorization code flow with PKCE
S256 and the `openid email` scopes. The signed ID token must include `sub`, `email`
and boolean `email_verified: true`. Do not log callback query strings at the proxy.
LDAP requires verified TLS and a unique search result. For internal CAs mount a PEM
bundle read-only and set `SSL_CERT_FILE` to its container path.

Register locally first (invitation required after the first account). The first use of
each provider requires the existing Focalboard password for the unique matching email
(case-insensitive). No new user is provisioned. Each account can link one identity per
method. Login then uses issuer + subject or directory URL + stable ID, not the email.
Changing the email never transfers a link. The local password still works, so disabling
an external identity alone does not revoke local access. Disabling a provider stops
new sign-ins through it but does not remove links or invalidate existing sessions.

Complete each step within five minutes in the same browser tab. Pending authorizations
and confirmations are single-use and held in memory; use sticky routing if running
multiple instances. Restart the sign-in flow after a failed confirmation or restart.
Back up the database before upgrading; the new `external_identities` table stores links.

## Alternative architectures

From the Focalboard project root directory:

```bash
docker build -f docker/Dockerfile --platform linux/arm64 -t focalboard .
docker run -it -v "fbdata:/opt/focalboard/data" -p 80:8000 focalboard
```

## Outgoing board webhooks

Disabled by default. In standalone multi-user mode, set `FOCALBOARD_BOARDWEBHOOKHOSTS`
(`boardWebhookHosts` in configuration) to a comma-separated list of trusted, exact
HTTPS hosts, for example `hooks.slack.com,chat.example.org:8443,automation.example.org`.
Restart the server. Back up your database before upgrading. Removing all hosts stops
board deliveries and hides the menu without deleting the settings.

Only allow services you trust with board data: administrators of each board can
choose **any path** on those hosts, including channels outside your organization on
shared services. Use a dedicated relay if you need tighter control. Use the exact
port when specified in the URL. Redirects, loopback, link-local and private network
destinations are blocked. This setting is independent of the existing global
`webhook_update`, which sends raw blocks and may cause duplicate notifications.

1. As a board admin, open **…** beside the new card button → **Webhooks** → **Add webhook**.
2. Enter a name, HTTPS URL, format, and at least one event. Optionally enter a
   random shared signing secret (16–256 ASCII characters). Save, then **Send test**.
   Testing uses the saved destination even when paused. Each board can have up to 10 hooks.
3. Edit a hook to change its format, events or enabled state. Blank URL and secret
   fields preserve saved values. If someone else edited or deleted the hook, the
   list refreshes without saving your changes. API clients must send the listed
   `revision` on `PUT` (409 for missing or stale revision, 404 for a deleted hook).
   Protect database access and backups: URLs and secrets
   are stored in the database, not returned by list requests or copied in board archives.
   Deleting a board removes its webhooks, even if the board is restored later.

**Generic JSON** examples use Unix milliseconds. Events are `card.created`
(including restores), `card.updated`, `card.deleted`, `comment.created` and manual `test`.
Card events omit comment fields; tests omit card, actor and comment fields.

```json
{"id":"event-id","event":"comment.created","timestamp":1760000000000,"boardId":"board-id","boardTitle":"Release","actorId":"user-id","cardId":"card-id","cardTitle":"Ship","commentId":"comment-id","comment":"Ready"}
```

**Mattermost / Slack message** sends `{"text":"[Release] New comment: Ship\nReady"}`
to an incoming webhook. Messages are limited to 3,500 characters.

For signed requests, compute HMAC-SHA256 using the shared secret over the ASCII
`X-Focalboard-Timestamp` (Unix seconds), a literal `.` and the **raw** request body.
Compare `sha256=` plus the lowercase hex digest with `X-Focalboard-Signature` in
constant time. Reject stale timestamps and deduplicate `X-Focalboard-Event-ID` on retries.

Automatic delivery is best effort, asynchronous and unordered. Return HTTP 2xx
within five seconds. Network errors, 408, 429 and 5xx are retried twice (after
one then four seconds); manual tests run once. Events may be lost on restart or
queue overflow. Check server logs for failed deliveries and full queues.

Events capture the board and card titles and matching subscriptions when queued.
New subscriptions do not receive earlier events. Before each attempt, including
retries, the worker skips subscriptions that were edited, paused or deleted.
Changes cannot cancel an HTTP request already in progress.

## Docker-Compose

Docker-Compose provides the option to automate the build and run step, or even include some of the steps from the [personal server setup](https://www.focalboard.com/download/personal-edition/ubuntu/).

To start the server, change directory to `focalboard/docker` and run:

```bash
docker-compose up
```

This will automatically build the focalboard image and start it with the http port mapping. These examples also create a persistent named volume called `fbdata`.

To run Focalboard with a nginx proxy and a postgres backend, change directory to `focalboard/docker` and run:

```bash
docker-compose -f docker-compose-db-nginx.yml up
```
