package main

// StatusDef — статус-эмодзи у ника. Набор фиксированный, произвольный текст не принимается.
type StatusDef struct {
	ID    string `json:"id"`
	Emoji string `json:"emoji"`
	Label string `json:"label"`
}

var statusList = []StatusDef{
	{"play", "🎮", "Играю"},
	{"sleep", "🌙", "Не беспокоить"},
	{"work", "🛠", "Занят"},
	{"music", "🎧", "Слушаю музыку"},
	{"afk", "💤", "Отошёл"},
	{"food", "🍕", "Перекусываю"},
	{"fire", "🔥", "В ударе"},
	{"love", "❤️", "Хорошее настроение"},
	{"focus", "🎯", "Сосредоточен"},
	{"study", "📚", "Учусь"},
}

func validStatus(id string) bool {
	if id == "" {
		return true
	}
	for _, s := range statusList {
		if s.ID == id {
			return true
		}
	}
	return false
}
