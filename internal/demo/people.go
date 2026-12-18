package demo

import (
	"fmt"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

const (
	deniz = "905550000001@s.whatsapp.net"
	ece   = "905550000002@s.whatsapp.net"
	mert  = "905550000003@s.whatsapp.net"
	selin = "905550000004@s.whatsapp.net"
	anne  = "905550000005@s.whatsapp.net"
	ekip  = "120000000000000001@g.us"
	saha  = "120000000000000002@g.us"
	kanal = "120000000000000003@newsletter"
	uzun  = "905550000006@s.whatsapp.net"
	arsiv = "905550000007@s.whatsapp.net"
	yogun = "905550000008@s.whatsapp.net"
)

func (a *account) fill(media files) {
	now := time.Now()
	a.people = map[string]string{deniz: "Deniz Aksoy", ece: "Ece Yıldız", mert: "Mert Can", selin: "Selin Kaya", anne: l("Annem", "Mom"), uzun: l("Abdurrahman Cemalettin Karahasanoğlu (Muhasebe)", "Abdurrahman Cemalettin Karahasanoğlu (Accounting)"), arsiv: l("Eski Ev Sahibi", "Old Landlord"), yogun: "Kerem"}
	a.people[self] = i18n.T("core.you")
	chat := func(jid, kind, name string) *wacli.Chat {
		c := &wacli.Chat{JID: jid, Kind: kind, Name: name}
		a.chats = append(a.chats, c)
		return c
	}
	chat(ekip, "group", l("Proje Ekibi", "Project Team")).Pinned = true
	for _, jid := range []string{deniz, ece, anne, uzun, yogun, arsiv} {
		chat(jid, "dm", a.people[jid])
	}
	a.chat(arsiv).Archived = true
	chat(saha, "group", l("Halı Saha ⚽ Perşembe", "Football ⚽ Thursday")).Muted = true
	chat(kanal, "channel", l("Şehir Haberleri", "City News"))

	at := func(minutes int) time.Time { return now.Add(-time.Duration(minutes) * time.Minute) }
	in := func(chat, who string, min int, text string) string {
		return a.add(wacli.Message{ChatJID: chat, SenderJID: who, Timestamp: at(min), Text: text})
	}
	out := func(chat string, min int, text string, t wacli.Tick) string {
		return a.add(wacli.Message{ChatJID: chat, FromMe: true, Timestamp: at(min), Text: text, Tick: t})
	}
	file := func(chat, who string, min int, kind, text, path, name string) string {
		id := a.add(wacli.Message{ChatJID: chat, SenderJID: who, FromMe: who == "", Timestamp: at(min), Text: text, MediaType: kind, Filename: name, Size: sizeOf(path), Tick: map[bool]wacli.Tick{true: wacli.TickRead}[who == ""]})
		a.files[id] = path
		return id
	}
	react := func(chat, id string, who ...string) {
		m := a.find(chat, id)
		for i := 0; i+1 < len(who); i += 2 {
			m.Reactions = append(m.Reactions, wacli.Reaction{Emoji: who[i+1], Sender: a.people[who[i]], SenderJID: who[i], At: m.Timestamp.Add(time.Minute)})
		}
	}

	for i := 60; i > 0; i-- {
		who := []string{deniz, mert, selin, ece}[i%4]
		in(ekip, who, 1500+i*7, []string{l("Toplantı notlarını dosyaya ekledim", "I added the meeting notes to the file"), l("Olur, bana uyar", "Sure, works for me"), l("Şu ekran hâlâ yavaş açılıyor, bir bakalım mı?", "That screen still opens slowly, shall we look at it?"), l("Güzel olmuş 👏", "Looks great 👏")}[i%4])
	}
	first := in(ekip, deniz, 48, l("Sunumun son hali bu, bakar mısınız?", "Here is the final deck, can you take a look?"))
	file(ekip, deniz, 47, wacli.MediaDocument, "", media.document, l("Sunum son hali.pdf", "Final deck.pdf"))
	file(ekip, ece, 44, wacli.MediaAudio, "", media.voice, "")
	photo := file(ekip, "", 36, wacli.MediaImage, l("Prova akşamından", "From the rehearsal"), media.photo, "")
	a.find(ekip, photo).Starred = true

	react(ekip, photo, deniz, "❤️", mert, "😂", ece, "❤️")
	a.detail[photo] = wacli.Detail{ReadBy: []wacli.Receipt{
		{Name: "Deniz Aksoy", JID: deniz, At: at(35)}, {Name: "Mert Can", JID: mert, At: at(34)},
		{Name: "Ece Yıldız", JID: ece, At: at(34)}, {Name: "Selin Kaya", JID: selin, At: at(31)},
	}}
	a.add(wacli.Message{ChatJID: ekip, SenderJID: mert, Timestamp: at(33), MediaType: wacli.MediaPoll, Poll: &wacli.Poll{Question: l("Prova ne zaman olsun?", "When should we rehearse?"), Selectable: 1, Options: []wacli.PollOption{{Text: l("Cuma 18.00", "Friday 6 pm"), Voters: []string{"Ece Yıldız", "Selin Kaya"}}, {Text: l("Cumartesi 11.00", "Saturday 11 am"), Voters: []string{"Mert Can"}}}}})
	q := a.add(wacli.Message{ChatJID: ekip, FromMe: true, Timestamp: at(30), Tick: wacli.TickRead, Text: l("Çok iyi duruyor. Üçüncü sayfadaki grafiğin rengini biraz açarsak projeksiyonda daha rahat okunur.", "Looks great. If we lighten the chart on page three it will read better on the projector."), Quote: &wacli.Quote{ID: first, Sender: "Deniz Aksoy", Text: l("Sunumun son hali bu, bakar mısınız?", "Here is the final deck, can you take a look?")}})
	react(ekip, q, deniz, "👍")
	last := out(ekip, 12, l("Yarın 10.00 olur mu herkese?", "Does 10 am tomorrow work for everyone?"), wacli.TickDelivered)
	react(ekip, last, deniz, "👍", ece, "👍", mert, "👍")
	a.find(ekip, last).ReadCount, a.find(ekip, last).DeliveredCount = 2, 4
	a.detail[last] = wacli.Detail{
		ReadBy:    []wacli.Receipt{{Name: "Deniz Aksoy", JID: deniz, At: at(11)}, {Name: "Ece Yıldız", JID: ece, At: at(9)}},
		Delivered: []wacli.Receipt{{Name: "Mert Can", JID: mert, At: at(12)}, {Name: "Selin Kaya", JID: selin, At: at(12)}},
	}
	in(ekip, selin, 6, l("Bana uyar", "Works for me"))
	in(ekip, mert, 5, l("Bana da. Adres: https://example.com/toplanti/oda-3", "Same here. Room: https://example.com/meeting/room-3"))
	in(ekip, mert, 5, l("Kahveler benden ☕", "Coffee is on me ☕"))
	a.chat(ekip).Unread, a.chat(ekip).UnreadCount = true, 3

	a.find(deniz, in(deniz, deniz, 21000, "https://example.com/aksoy")).Starred = true
	file(deniz, deniz, 20995, wacli.MediaDocument, "", media.document, l("Portfolyo.pdf", "Portfolio.pdf"))
	for _, minutes := range []int{20990, 3000, 185} {
		file(deniz, deniz, minutes, wacli.MediaImage, l("Sahil", "The coast"), media.photo, "")
	}
	in(deniz, deniz, 95, l("Akşam müsait misin?", "Free tonight?"))
	out(deniz, 93, l("8'den sonra evdeyim", "I'm home after 8"), wacli.TickRead)
	file(deniz, deniz, 60, wacli.MediaAudio, "", media.short, "")
	file(deniz, deniz, 59, wacli.MediaAudio, "", media.voice, "")
	if media.video != "" {
		file(deniz, deniz, 40, wacli.MediaVideo, l("Şuna bak", "Look at this"), media.video, "")
	}
	file(deniz, deniz, 22, wacli.MediaSticker, "", media.sticker, "")
	in(deniz, deniz, 20, l("Tamam, ararım o zaman", "Great, I'll call you then"))

	in(ece, ece, 1300, l("Kitabı bitirdim, sana bırakayım mı?", "I finished the book, want me to drop it off?"))
	file(ece, ece, 1290, wacli.MediaAudio, "", media.voice, "")
	a.chat(ece).Unread, a.chat(ece).UnreadCount = true, 1
	in(anne, anne, 130, l("Yemek hazır", "Dinner is ready"))
	out(anne, 128, l("Tamam, geliyorum", "Coming!"), wacli.TickRead)
	in(uzun, uzun, 3000, l("Faturanın uzun açıklaması: ", "About the invoice: ")+longText)
	in(uzun, uzun, 2990, "https://example.com/"+"cokuzunbirbaglanti/cokuzunbirbaglanti/cokuzunbirbaglanti/cokuzunbirbaglanti/cokuzunbirbaglanti?x=1")
	a.add(wacli.Message{ChatJID: uzun, SenderJID: uzun, Timestamp: at(2980), Revoked: true})
	in(saha, mert, 2000, l("21.00 uygun mu herkese 👨‍👩‍👧‍👦🇹🇷", "9 pm ok for everyone? 👨‍👩‍👧‍👦⚽"))
	a.add(wacli.Message{ChatJID: saha, SenderJID: deniz, Timestamp: at(1990), MediaType: wacli.MediaLocation, Location: &wacli.Location{Lat: 41.0082, Lng: 28.9784, Name: l("Merkez Halı Saha", "Central Pitch")}})
	in(kanal, kanal, 600, l("Hafta sonu yağmur bekleniyor.", "Rain is expected this weekend."))
	in(arsiv, arsiv, 90000, l("Depozitoyu yatırdım", "I sent the deposit"))
	for i := 400; i > 0; i-- {
		if i%3 == 0 {
			out(yogun, 4000+i*3, fmt.Sprintf(l("Cevap %d", "Reply %d"), i), wacli.TickRead)
		} else {
			in(yogun, yogun, 4000+i*3, fmt.Sprintf(l("Eski mesaj %d, kaydırmayı denemek için biraz uzun tutuldu ki satır kırılsın ve baloncuk büyüsün.", "Old message %d, kept a little long so the line wraps and the bubble grows."), i))
		}
	}
}

func l(tr, en string) string {
	if i18n.Lang() == i18n.Turkish {
		return tr
	}
	return en
}

var longTextEN = "every line was checked, two rows had a rounding difference and the corrected version is attached. Shipping is on its own line and the discount comes off the total. If you approve I will issue it today, otherwise tomorrow morning. The refund from last month still looks open, a short reply would let me close it the same day."

const longText = "kalemler tek tek kontrol edildi, iki satırda yuvarlama farkı çıktı, düzeltilmiş hali ekte. Kargo bedeli ayrı satırda görünüyor, iskonto genel toplamdan düşüldü. Onay verirseniz bugün kesiyorum, vermezseniz yarın sabaha kalır. Ayrıca geçen ayki iade hâlâ açık görünüyor, onun için de kısa bir dönüş yaparsanız aynı gün kapatırım."
