# Security

Report a vulnerability through **Security → Report a vulnerability** on GitHub, not in a public issue.

Did your bot token leak? Reset it at once on the Bot page of the [Discord Developer Portal](https://discord.com/developers/applications). The old token stops working immediately. Then run `INSTALL.cmd` again.

## What to know

- The token in `.env` controls the bot. Anyone who can read the file can use it.
- What people say in a call reaches Claude as text. The skill tells Claude to accept tasks only from the owner's voice and to ask before actions with consequences. A language model can still make mistakes, so do not connect accounts you cannot afford to have misused.
- `reply_in_discord` can only answer messages that tagged the bot. It cannot write elsewhere or ping everyone.
