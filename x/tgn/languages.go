package tgn

import (
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
)

var loadLanguagesMap = sync.OnceValues(func() (map[string]string, error) {

	r, err := FS.Open("languages.json")

	if err != nil {
		return nil, err
	}

	var lang_map map[string]string

	dec := json.NewDecoder(r)
	err = dec.Decode(&lang_map)

	if err != nil {
		return nil, err
	}

	return lang_map, nil
})

// TgnToWhosOnFirstLanguagesMap returns the mapping of Getty TGN language names to Who's On First language tags.
func TgnToWhosOnFirstLanguagesMap() (map[string]string, error) {
	return loadLanguagesMap()
}

// TgnToWhosOnFirstLanguage returns the Who's On First language code and tag for tgn_lang.
func TgnToWhosOnFirstLanguage(tgn_lang string) (string, string) {

	lang_map, err := loadLanguagesMap()

	if err != nil {
		slog.Error("Unable to load languages map", "error", err)
		return "und", "preferred"
	}

	lang, ok := lang_map[tgn_lang]

	if !ok {
		// slog.Warn("TGN language not found", "lang", tgn_lang)
		return "und", "preferred"
	}

	parts := strings.Split(lang, "-x-")

	if len(parts) == 1 {
		return parts[0], "preferred"
	}

	return parts[0], parts[1]
}
