# Vendored: Erisa/discord-oidc-worker

Copied from <https://github.com/Erisa/discord-oidc-worker> at commit
`ba7b6843b0420e61034861e4e5c02dc9d05c88d9` (MIT, see `LICENSE`). It lets
Cloudflare Access sign people in with Discord.

It mints the identity Access trusts, so it is reviewed as code we own: every
change here, including an upstream update, is read as a diff before it is
deployed. Our changes since the copy are the commits after the one that added
this file (`git log -- infra/access-oidc`).

Where this differs from upstream's `README.md`: there is no `config.json`.
`wrangler.jsonc` holds the settings (`CLIENT_ID`, `REDIRECT_URL`, the KV
namespace, the hostname), `DISCORD_CLIENT_SECRET` is a Worker secret, and
Workers Builds deploys it from `main`. The token endpoint also requires the
client's id and secret, and `npm test` runs the tests in `test/`.

Roles: with the secret `DISCORD_TOKEN` (a bot's token) and `ROLE_SERVERS`
(server ids, comma-separated) set, a sign-in carries a `roles:<server id>`
claim listing the person's role ids in each server. Unlike upstream, the
Worker asks Discord as the bot without the person's list of servers, so the
auth URL stays `/authorize/email`. The bot must be in each server and needs
no permission there. Someone who is not in a server, or any unclear answer
from Discord, gives no claim for it, and the sign-in goes on without.
