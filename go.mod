module github.com/daanvdbdaan/discord-notetaker

go 1.26.0

require (
	github.com/Mihonarium/discordgo v0.26.2-0.20261205003450-6bcc7fd7e458
	github.com/google/uuid v1.6.0
	github.com/joho/godotenv v1.5.1
	github.com/modelcontextprotocol/go-sdk v1.9.1
	github.com/sirupsen/logrus v1.10.2
	github.com/stretchr/testify v1.12.1
	github.com/thomas-vilte/dave-go v0.6.2
	layeh.com/gopus v0.0.0-20210501142526-1ee02d434e32
)

require (
	github.com/disgoorg/godave v0.3.0 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/gorilla/websocket v1.5.3 // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/stretchr/objx v0.5.3 // indirect
	github.com/thomas-vilte/mls-go v1.11.0 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	golang.org/x/sync v0.20.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/time v0.15.0 // indirect
)

replace github.com/Mihonarium/discordgo => ./third_party/discordgo
