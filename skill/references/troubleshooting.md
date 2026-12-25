# Troubleshooting

Start with `get_bot_status`. Logs are in `%LOCALAPPDATA%\Claude\logs`, in a file with `discord-notetaker` in its name. Remove tokens and private conversation before you share them.

| What you see | Cause and fix |
|---|---|
| New functions are missing after an update | Claude Desktop still runs the old program. Closing the window is not enough; quit it from the system tray |
| No `discord-notetaker` tools | Claude Desktop is closed or was not restarted, or the installation did not finish. Look for `installed.txt` in the folder |
| Settings do not show the bot | Some installations read their settings from `AppData\Local\Packages\Claude_*`. The installer updates both places; run it again |
| `Connected: false`, or the installer cannot connect | The token is wrong. Run `INSTALL.cmd` again and type `n` |
| `user is not in any voice channel` | Wrong user ID, another Discord account, or the bot is not on that server |
| `timeout waiting for voice` | The bot retries by itself. If it keeps failing, check the Connect permission on that channel and look for 4017 in the logs |
| The bot is in the call but no text appears | The speaker is muted, or the computer is still working. Look at `Speakers waiting for transcription` |
| A name like `Unknown-...` | The speaker turns their microphone off and on once |
| Many wrong words | Set `WHISPER_LANGUAGE` and try `ggml-large-v3-turbo-q5_0.bin`. This needs a fast processor |
| Text arrives later and later | The computer cannot keep up. Try `ggml-base-q5_1.bin`. The bot works through the backlog |
| No answer to a tag | The user tagged the role instead of the bot, or the bot lacks Send Messages in that channel |
| "Claude is not listening right now" | No chat is following the call |
| No new chat opens | A break of under ten minutes counts as the same call. Otherwise check `NEW_CALL_PROMPT` |

Models are at https://huggingface.co/ggerganov/whisper.cpp. Put the file in `models` and set `WHISPER_MODEL_PATH`.

Transcripts of earlier calls are in `transcripts`, as a readable `.txt` and as `.jsonl` for the bot. `list_sessions` still knows them after a restart.
