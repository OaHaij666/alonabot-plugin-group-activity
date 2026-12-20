package main

import (
	"log/slog"
	"os"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/OaHaij666/alonabot-plugin-group-activity/internal/bot"
)

func New() *sdk.Plugin {
	p := sdk.NewPlugin()
	bot.Register(p)
	return p
}

func main() {
	if err := sdk.Run(New()); err != nil {
		slog.Error("Group activity plugin stopped", "error", err)
		os.Exit(1)
	}
}
