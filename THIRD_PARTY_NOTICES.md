# Third party software

Discord Notetaker is based on [fankserver/discord-voice-mcp](https://github.com/fankserver/discord-voice-mcp) at commit `07c5df5`, Copyright (c) 2025 Fankserver, MIT License. The bot, audio pipeline and MCP server started there. See [LICENSE](LICENSE).

The program contains these projects:

| Project | License |
|---|---|
| [Mihonarium/discordgo](https://github.com/Mihonarium/discordgo), a fork of bwmarrin/discordgo, with one change | BSD 3-Clause |
| [thomas-vilte/dave-go](https://github.com/thomas-vilte/dave-go) | Apache 2.0 |
| [thomas-vilte/mls-go](https://github.com/thomas-vilte/mls-go) | MIT |
| [disgoorg/godave](https://github.com/disgoorg/godave) | Apache 2.0 |
| [modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) | MIT |
| [layeh/gopus](https://github.com/layeh/gopus) with [Opus](https://opus-codec.org) | Public domain, BSD 3-Clause |
| [gorilla/websocket](https://github.com/gorilla/websocket) | BSD 2-Clause |
| [google/uuid](https://github.com/google/uuid) | BSD 3-Clause |
| [joho/godotenv](https://github.com/joho/godotenv), [sirupsen/logrus](https://github.com/sirupsen/logrus) | MIT |

The full license texts are in the `licenses` folder of the Windows package. That package also contains [whisper.cpp](https://github.com/ggml-org/whisper.cpp) (MIT), built with [a small patch](patches/whisper-windows.patch).

The installer downloads these files from their publishers and checks their SHA-256:

- [FFmpeg](https://ffmpeg.org) from the [imageio-ffmpeg](https://pypi.org/project/imageio-ffmpeg/) package, under the GPL
- The Whisper speech model by OpenAI (MIT), converted by [ggerganov/whisper.cpp](https://huggingface.co/ggerganov/whisper.cpp)
