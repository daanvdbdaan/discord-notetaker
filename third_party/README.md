# Changed copies of dependencies

## discordgo

[Mihonarium/discordgo](https://github.com/Mihonarium/discordgo) at commit `6bcc7fd`, BSD 3-Clause, without its examples, docs and tests. One change in `voice.go`: the bot identifies itself before it sends the first heartbeat. In the original order Discord sometimes refused the first voice connection with code 4003, and joining a call took much longer.

Remove this copy and the `replace` line in `go.mod` once the change is in the original.
