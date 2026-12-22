package i18n

func init() {
	Add(map[string][2]string{
		"main.flag_sync":       {"kaçan mesajları sessizce al ve çık", "Fetch missed messages quietly and exit"},
		"background.row":       {"Arka plan senkronu", "Background sync"},
		"background.desc":      {"watui kapalıyken mesajları %d dakikada bir al", "Fetch messages every %d minutes while watui is closed"},
		"background.failed":    {"Arka plan senkronu ayarlanamadı", "Couldn't set up background sync"},
		"background.on":        {"watui kapalıyken de mesajlar güncel kalacak", "Messages will stay up to date while watui is closed"},
		"background.loggedOut": {"WhatsApp oturumu kapanmış. watui'yi açıp yeniden bağlan.", "This device was logged out of WhatsApp. Open watui to link it again."},
		"background.stored":    {"%d mesaj alındı", "%d messages fetched"},
		"background.busy":      {"watui açık, senkron zaten çalışıyor", "watui is open and already syncing"},
		"background.demo":      {"Demo modunda senkron yok", "There is nothing to sync in demo mode"},
		"catchup.count":        {"Kaçan mesajlar alınıyor %d / %d", "Catching up %d / %d"},
		"catchup.minutes":      {" · ~%d dk", " · ~%d min"},
		"catchup.soon":         {" · 1 dakikadan az", " · under a minute"},
		"catchup.done":         {"%d kaçan mesaj alındı", "Caught up on %d messages"},
	})
}
