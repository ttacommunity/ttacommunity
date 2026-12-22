// What a member needs for Pulse's ready check to reach them on Discord.
package store

// DiscordStatus is where a member stands with the official TTA Discord: State is member, not-member, no-login (no
// Discord sign-in), off (the site has no bot) or unavailable (Discord did not answer), and Server is its name when known.
type DiscordStatus struct {
	State  string
	Server string
}
