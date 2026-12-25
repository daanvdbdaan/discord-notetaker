# Installing

The bot runs on Windows, on the computer with Claude Desktop. There is no package for Mac or Linux yet; say so plainly.

You prepare everything and the user enters the token. The token gives full control over the bot. So never ask for it in the chat, do not read `.env`, and take no screenshot of the page that shows it.

## 1. Put the files on the computer

`assets/discord-notetaker` holds the program, Whisper and the installer. The installer downloads ffmpeg and the speech model. If that folder is missing, use `discord-notetaker-windows.zip` from https://github.com/daanvdbdaan/discord-notetaker/releases/latest.

1. Use `device_request_folder_access` to ask for an existing folder, preferably `~/Claude`, otherwise `~/Documents`. Without `mcp__remote-devices__` tools, send a zip of the folder with SendUserFile and let the user unpack it.
2. Zip the folder, put the zip in `/mnt/user-data/outputs` and copy it with `device_commit_files`.
3. Unpack it with `device_bash` and check that `discord-notetaker.exe` exists.

To update an existing installation, keep `.env` and `transcripts`. Windows locks a running program: rename the old `.exe` first, then put the new one in place.

## 2. Create the bot in Discord

Do this in a browser if you have one, otherwise guide the user. They sign in and pass any check for robots themselves.

1. Open https://discord.com/developers/applications and choose New Application. Ask first whether you may accept the developer terms for them. Discord refused a name with "Claude" in it; "Notetaker" with something personal works.
2. Note the Application ID.
3. Leave the three Privileged Gateway Intents on the Bot page off. The bot does not need them.
4. Give the user this link with the ID filled in. They pick their server and choose Authorize, for which they need the Manage Server permission. Without a server they can create one for free in Discord.

   `https://discord.com/oauth2/authorize?client_id=APPLICATION_ID&permissions=1117184&scope=bot`

   This is View Channels, Connect, Send Messages and Read Message History.

A bot only works in channels on a server, not in private or group calls.

## 3. What the user does

Give these as numbered steps.

1. In Discord: Settings, Advanced, turn on Developer Mode. Then click their own avatar and choose Copy User ID.
2. On `https://discord.com/developers/applications/APPLICATION_ID/bot`, choose Reset Token and copy it.
3. Double-click `INSTALL.cmd` in the folder. Paste the token, then the user ID, and choose the language they speak. The token stays hidden.
4. Wait for the green word Done. The installer tests the connection and sets up Claude Desktop, with a backup of the old settings.
5. Quit Claude Desktop completely from the system tray and open it again.

The program has no digital signature. If Windows blocks it, let the user decide, and do not advise turning protection off.

## 4. Check

`installed.txt` in the folder shows that the installer reached the end. Then find the tools with ToolSearch, call `get_bot_status`, and have the user say something in a voice channel. Check the text with `wait_for_speech` before you say that it works.

## What the user should know

- Claude Desktop must stay open. If it closes, the bot leaves the call. What was written is kept.
- A new call opens a chat in Claude Desktop with the request filled in. They press Enter themselves, because Claude does not send a prefilled prompt.
- Listening uses their limits for as long as it runs.

The settings in `.env` are explained in the README of the project. Change single lines only, never show the first two, and restart Claude Desktop afterwards.
