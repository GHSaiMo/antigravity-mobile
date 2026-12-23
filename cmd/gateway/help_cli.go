package main

import (
	"os"

	"antigravity-mobile/internal/i18n"
)

func runHelpCmd() {
	i18n.CLIPrint(os.Stdout, i18n.CatKV("cli.help.main", "version", Version)+i18n.Cat("cli.help.main_extra_flags"))
}
