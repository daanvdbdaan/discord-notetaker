# Changelog

## 0.1.0

First version, based on [fankserver/discord-voice-mcp](https://github.com/fankserver/discord-voice-mcp).

- Supports Discord's mandatory end-to-end voice encryption (DAVE)
- Follows you in and out of voice channels, and reconnects
- Live listening through `wait_for_speech`, with the owner's voice marked
- Answers messages that tag the bot, and says so when Claude is not listening
- Saves every sentence to disk while the call runs
- Transcribes the end of a sentence without waiting for the speaker to continue
- Keeps sentences whole and makes large speech models fast enough for live use
- Decodes every speaker separately, so voices do not distort each other
- Opens a Claude chat when a call starts
- Shares one bot between all copies that Claude Desktop starts, so they do not push each other out of the call
- Windows package with installer, and a skill for Claude
