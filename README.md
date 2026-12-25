<p align="center">
  <img src="docs/banner.svg" alt="Discord Notetaker: talk in your call, Claude listens, does the work and writes the notes" width="100%">
</p>

<p align="center">
  <a href="https://github.com/daanvdbdaan/discord-notetaker/actions/workflows/ci.yml"><img src="https://github.com/daanvdbdaan/discord-notetaker/actions/workflows/ci.yml/badge.svg" alt="CI status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
  <img src="https://img.shields.io/badge/platform-Windows%2010%20%7C%2011-lightgrey" alt="Windows 10 and 11">
</p>

Discord Notetaker puts Claude in your Discord voice calls. A bot joins when you do, turns speech into text **on your own computer**, and passes it to Claude while you talk. Ask for something out loud and Claude starts on it. When you hang up, you get meeting notes.

No speech API key and no transcription bill.

> **Status: beta.** It works on Windows with Claude Desktop. Expect rough edges, and please [report them](https://github.com/daanvdbdaan/discord-notetaker/issues).

## What it does

- **Joins by itself.** The bot follows you in and out of voice channels.
- **Writes everything down.** Each sentence goes to disk at once with the speaker's name and the time, so a crash in hour three does not cost you hours one and two.
- **Does what you say.** "Claude, make a spreadsheet of these prices." Long tasks run in the background while Claude keeps listening.
- **Answers in chat.** Tag the bot in a text channel and it replies there. If Claude is not listening, the bot says so and opens a chat for you.
- **Sums up.** After the call Claude writes the decisions, action items and open questions into a document.
- **Speaks your language.** Whisper understands dozens of languages, and also detects them.

## What it looks like

```text
[14:02:11] OWNER alice: Claude, make a budget for the trip. Four people, three nights.
[14:02:19] OTHER bob: I can drive, so we save the train.
[14:03:40] MESSAGE id=1331 OWNER alice: what did bob say about transport?
CALL ENDED
```

Claude reads this live. It builds the budget, answers the message in Discord, and writes the notes at the end.

## Get started

You need Windows 10 or 11, a processor from about the last ten years (with AVX2), [Claude Desktop](https://claude.ai/download) and a Discord server where you may add bots.

### Let Claude install it

1. Download `discord-notetaker.skill` from the [latest release](https://github.com/daanvdbdaan/discord-notetaker/releases/latest) and add it to your skills in Claude.
2. Ask Claude: **Install the Discord notetaker.**

Claude puts the files in place and walks you through the rest. You paste the bot token into the installer yourself, never into the chat.

### Or do it yourself

1. **Create the bot.** Open the [Discord Developer Portal](https://discord.com/developers/applications), choose **New Application** and copy the **Application ID**. Leave the privileged intents off.
2. **Invite it.** Put your Application ID in this link and open it:
   ```text
   https://discord.com/oauth2/authorize?client_id=APPLICATION_ID&permissions=1117184&scope=bot
   ```
3. **Copy two things.** On the **Bot** page, choose **Reset Token** and copy it. In Discord, turn on Settings → Advanced → Developer Mode, click your avatar and choose **Copy User ID**.
4. **Install.** Unzip `discord-notetaker-windows.zip` from the [latest release](https://github.com/daanvdbdaan/discord-notetaker/releases/latest) in a folder where it can stay, and run `INSTALL.cmd`. It downloads about 230 MB, tests the connection and sets up Claude Desktop.
5. **Restart Claude Desktop.** Closing the window is not enough: right-click its icon in the system tray and choose Quit.
6. **Add the skill** `discord-notetaker.skill` to Claude. It teaches Claude how to follow a call and write good notes.

Join a voice channel. Claude opens a new chat with the request filled in. Press Enter and talk.

## How it works

```mermaid
flowchart LR
  D[Discord voice call] -->|encrypted audio| B[Bot on your PC]
  B --> W[Whisper on your PC]
  W --> T[(Transcript on disk)]
  T -->|text through MCP| C[Claude]
  C --> A[Tasks and notes]
  C -->|replies when tagged| D
```

Claude Desktop can start the program more than once. All copies share one bot in the background, which leaves Discord 20 seconds after the last one stops.

The bot is an [MCP](https://modelcontextprotocol.io) server written in Go. Claude calls `wait_for_speech` in a loop. The call returns when someone pauses, tags the bot, or hangs up. A cursor makes sure Claude misses and repeats nothing. The [skill](skill/SKILL.md) tells Claude what to do with it.

| Tool | What it does |
|---|---|
| `wait_for_speech` | Waits for new speech, a message to the bot, or the start or end of a call |
| `reply_in_discord` | Answers a message that tagged the bot |
| `get_transcript`, `list_sessions`, `export_session` | Read this call or earlier ones |
| `join_my_voice_channel`, `leave_voice_channel`, `follow_me` | Control the bot |
| `join_specific_channel`, `get_bot_status` | Join by ID, and check the connection |

Any MCP client that can start a local program can use these tools. Only Claude Desktop is tested.

## Privacy

- **Audio stays on your computer.** The bot does not save it.
- **Logs hold names and times**, not what people say.
- **Text goes to Claude** when Claude reads it, under your Claude plan's privacy settings.
- **Transcripts stay in the `transcripts` folder** as plain text until you delete them.
- **The bot token is in `.env`** as plain text. Treat that file like a password.

**Tell everyone in the call before you record.** In many places the law requires their consent, and it is the decent thing to do.

Only your own voice can give Claude tasks. Words from others count as conversation. The skill also tells Claude to ask you in the chat before it sends, buys, publishes or deletes something. This is an instruction to Claude and not a technical lock, so keep an eye on what it does, and remember that anyone at your microphone sounds like you.

## Good to know

- Claude Desktop must stay open. The bot stops when it closes.
- You press Enter to start each call's chat. Claude does not send a prefilled prompt by itself.
- Listening uses your Claude limits for as long as it runs. If they run out, the bot keeps writing and you can ask for the notes later.
- The bot works in server channels. Discord does not allow bots in private calls.
- It listens and writes. It does not talk back.
- The programs are not code signed, so Windows may warn you. You can [build them yourself](CONTRIBUTING.md) or compare them with `SHA256SUMS`.

## Settings

Edit `.env` next to the program and restart Claude Desktop.

| Setting | Meaning |
|---|---|
| `WHISPER_LANGUAGE` | Language code such as `en`, or `auto` |
| `WHISPER_MODEL_PATH` | Speech model. On a fast processor, [`ggml-large-v3-turbo-q5_0.bin`](https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin) understands accents and other languages far better. Put it in `models` |
| `WHISPER_THREADS` | Processor threads per speaker. Two speakers are transcribed at once |
| `AUTO_FOLLOW` | `true` lets the bot follow you |
| `NEW_CALL_PROMPT` | Text for the chat that opens with a new call. Remove it to open none |
| `NOT_LISTENING_TEXT` | Reply when you tag the bot while Claude is not listening |
| `VAD_MAX_SEGMENT_DURATION_S` | Longest piece of speech per transcription, in seconds (default 12) |
| `VAD_SENTENCE_END_SILENCE_MS` | Pause that ends a sentence, in milliseconds (default 800) |

Something wrong? See [troubleshooting](skill/references/troubleshooting.md).

## Help out

Ideas that would help most: a Mac and Linux package, GPU support, code signing, and reports on how well your language works. Read [CONTRIBUTING.md](CONTRIBUTING.md) to build and test it.

If it saves you from taking notes, a star helps others find it.

## Credits

Built on [fankserver/discord-voice-mcp](https://github.com/fankserver/discord-voice-mcp), with [whisper.cpp](https://github.com/ggml-org/whisper.cpp), [dave-go](https://github.com/thomas-vilte/dave-go) and [a discordgo fork](https://github.com/Mihonarium/discordgo) for Discord's end-to-end encryption. See [third party notices](THIRD_PARTY_NOTICES.md).

[MIT licensed](LICENSE). This is an independent project, not made or endorsed by Discord or Anthropic.
