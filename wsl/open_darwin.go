package main

import (
	"errors"
	"os"
	"path/filepath"
)

// installedDeck 是装好的 Deck.app 里的程序。直接运行它，参数会转给已经开着的那个。
func installedDeck() (string, error) {
	home, _ := os.UserHomeDir()
	for _, dir := range []string{filepath.Join(home, "Applications"), "/Applications"} {
		exe := filepath.Join(dir, "Deck.app/Contents/MacOS/Deck")
		if st, err := os.Stat(exe); err == nil && !st.IsDir() {
			return exe, nil
		}
	}
	return "", errors.New("还没安装 Deck：「应用程序」里没有 Deck.app")
}
