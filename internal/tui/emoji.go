package tui

import (
	"context"
	"slices"
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type emojiEntry struct{ icon, keywords, category string }

var emojiCatalog = func() []emojiEntry {
	var out []emojiEntry
	for _, group := range []struct{ key, lines string }{
		{"ui.emoji.faces", `
😊 gül gülümse mutlu smile happy
😂 gül kahkaha yaş laugh joy tears
😀 gül sırıt grin smile
😄 gül neşeli laugh happy
😁 diş gül grin teeth
😅 ter gül sweat smile
🤣 kahkaha yuvarlan laugh rofl
🙂 hafif gül smile slight
🙃 ters yüz upside down
😉 göz kırp wink
😌 rahat huzur relieved
😍 aşk kalpli göz love heart eyes
🥰 sevgi aşk kalp love hearts
😘 öpücük öp kiss
😋 lezzetli yemek yum tasty
😛 dil tongue
😜 şaka dil wink tongue
🤨 kaş şüphe eyebrow doubt
🤓 gözlük inek nerd
😎 havalı gözlük cool sunglasses
🤩 yıldız hayran star struck
🥳 parti kutla party celebrate
😏 sırıt sinsi smirk
😔 düşünceli üzgün sad pensive
😕 kafası karışık confused
☹️ üzgün somurt frown
🥺 lütfen yalvar please pleading
😢 ağla üzgün cry sad
😭 ağla hıçkır sob cry
😠 kızgın sinir angry
😡 öfke kızgın rage mad
🤯 şok beyin mind blown
😳 utan kızar blush flushed
🥵 sıcak ter hot
🥶 soğuk don cold frozen
😱 korku çığlık scream shock
🤗 sarıl kucak hug
🤔 düşün acaba think hmm
🫣 gizle bak peek
🤭 gül ağız giggle oops
🫡 selam asker salute
🤫 sus sessiz shh quiet
🫠 erime sıcak melt
😐 ifadesiz normal neutral
😬 diş garip grimace
🙄 göz devir roll eyes
😮 şaşır vay wow surprise
🥱 esne uykulu yawn
😴 uyu uyku sleep
🤢 mide bulantı sick nauseous
🤮 kus hasta vomit
🤧 hapşır sneeze
😷 maske hasta mask sick
🤒 ateş hasta fever sick
😈 şeytan mor devil
👻 hayalet ghost
💀 kafatası ölüm skull dead
👽 uzaylı alien
🤖 robot makine machine
💩 kaka poop
🤡 palyaço clown
😻 kedi aşık cat love`},
		{"ui.emoji.hands", `
👍 beğen tamam iyi like yes thumbs up
👎 beğenme hayır dislike thumbs down
👏 alkış tebrik clap applause
🙏 dua teşekkür lütfen pray thanks please
🙌 eller kutla celebrate hands
🫶 el kalp sevgi heart hands
🤝 anlaşma tokalaş handshake deal
👋 selam merhaba hoşça bye wave hello
👌 tamam süper ok perfect
✌️ zafer barış peace victory
🤞 şans parmak luck crossed
🤟 sevgi işaret love sign
🤘 rock müzik boynuz horns music
🤙 ara telefon call me
🤌 parmak ne pinched fingers
🤏 az küçük tiny pinch
✋ dur el stop hand
💪 güç kas muscle strong
👊 yumruk fist punch
✊ yumruk diren fist
👆 yukarı işaret point up
👇 aşağı işaret point down
👈 sol işaret point left
👉 sağ işaret point right
☝️ bir yukarı one up
🫵 sen işaret you point
✍️ yaz imza write
👀 göz bak eyes look
👂 kulak dinle ear listen
💋 öpücük dudak kiss lips
🧠 beyin akıl brain
👶 bebek baby
👩 kadın woman
👨 erkek man
🤷 bilmem omuz shrug
🤦 yüz utanç facepalm
💃 dans dance
👑 taç kral crown king`},
		{"ui.emoji.hearts", `
❤️ kalp kırmızı aşk heart red love
🧡 turuncu kalp orange heart
💛 sarı kalp yellow heart
💚 yeşil kalp green heart
💙 mavi kalp blue heart
💜 mor kalp purple heart
🖤 siyah kalp black heart
🤍 beyaz kalp white heart
🤎 kahverengi kalp brown heart
🩷 pembe kalp pink heart
💔 kırık kalp broken heart
❤️‍🔥 yanan kalp heart fire
💕 iki kalp sevgi two hearts
💖 parlayan kalp sparkling heart
💘 ok kalp cupid heart
💌 aşk mektup love letter
💯 yüz tam hundred perfect
🔥 fire ateş alev flame
✨ parıltı yıldız sparkle stars
⭐ yıldız star
🌟 parlak yıldız glowing star
💥 patlama boom
🎉 kutlama parti party tada
🎊 konfeti kutlama confetti
🎈 balon kutlama balloon
🎁 hediye paket gift present
🎂 pasta doğum günü cake birthday
🥂 kadeh kutlama cheers`},
		{"ui.emoji.nature", `
🐶 köpek dog puppy
🐱 kedi cat kitten
🐭 fare mouse
🐰 tavşan rabbit bunny
🦊 tilki fox
🐻 ayı bear
🐼 panda ayı bear
🐯 kaplan tiger
🦁 aslan lion
🐸 kurbağa frog
🐵 maymun monkey
🙈 görmedim maymun see monkey
🙉 duymadım maymun hear monkey
🙊 söylemedim maymun speak monkey
🐔 tavuk chicken
🐧 penguen penguin
🐦 kuş bird
🐥 civciv chick
🦋 kelebek butterfly
🐝 arı bee
🐢 kaplumbağa turtle
🐍 yılan snake
🐬 yunus dolphin
🐟 balık fish
🦄 tekboynuz unicorn
🌹 gül çiçek rose flower
🌷 lale tulip
🌻 ayçiçeği sunflower
🌸 çiçek kiraz blossom flower
🍀 şans yonca luck clover
🌿 yaprak ot leaf herb
🌳 ağaç tree
🌵 kaktüs cactus
☀️ güneş sun sunny
🌙 ay gece moon night
🌈 gökkuşağı rainbow
☁️ bulut cloud
🌧️ yağmur rain
⚡ şimşek elektrik lightning
❄️ kar snow
🌊 dalga deniz wave ocean`},
		{"ui.emoji.food", `
🍎 elma apple
🍊 portakal orange
🍋 limon lemon
🍌 muz banana
🍉 karpuz watermelon
🍓 çilek strawberry
🍒 kiraz cherry
🍇 üzüm grapes
🍑 şeftali peach
🥑 avokado avocado
🍕 pizza dilim slice
🍔 hamburger yemek burger
🍟 patates kızartma fries
🥪 sandviç sandwich
🌮 taco yemek food
🥗 salata salad
🍝 makarna pasta spaghetti
🍣 suşi sushi
🍿 mısır film popcorn
🍦 dondurma ice cream
🍩 çörek donut
🍪 kurabiye cookie
🍫 çikolata chocolate
🍰 pasta kek cake
☕ kahve çay coffee tea
🍵 çay tea
🧃 meyve suyu juice
🍺 bira beer
🍻 bira şerefe cheers beers
🍷 şarap wine`},
		{"ui.emoji.travel", `
🚀 roket uzay rocket space
🚗 araba otomobil car
🚕 taksi taxi
🚌 otobüs bus
🚲 bisiklet bike
🏍️ motosiklet motorcycle
🚂 tren train
✈️ uçak seyahat plane travel
🚢 gemi ship
🏠 ev home house
🏖️ tatil plaj beach
🌍 dünya earth world
📍 konum yer location pin
🇹🇷 türkiye bayrak turkey flag
⚽ futbol top soccer football
🏀 basketbol basketball
🎾 tenis tennis
🏆 kupa şampiyon trophy win
🥇 altın madalya gold medal
🎮 oyun game
🎯 hedef target
🎸 gitar guitar
🎵 müzik nota music
🎧 kulaklık headphones
🎬 film movie`},
		{"ui.emoji.objects", `
📱 telefon phone
💻 bilgisayar computer laptop
📷 fotoğraf kamera camera
💡 fikir ampul idea light
🔋 pil battery
🔑 anahtar key
🔒 kilit lock
💰 para money
💎 elmas diamond
📚 kitap ders books
📝 not yaz note memo
📌 sabitle raptiye pin
📅 takvim calendar
⏰ alarm saat clock
⏳ zaman kum hourglass
📞 ara telefon call phone
🔔 zil bildirim bell
💬 mesaj sohbet message chat
📢 duyuru megaphone
🔗 bağlantı link
✅ onay tamam check done
❌ çarpı hayır cross no
⚠️ uyarı warning
❓ soru question
❗ ünlem exclamation
♻️ geri dönüşüm recycle
➡️ sağ ok right arrow
⬅️ sol ok left arrow
⬆️ yukarı ok up arrow
⬇️ aşağı ok down arrow`},
	} {
		for line := range strings.SplitSeq(strings.TrimSpace(group.lines), "\n") {
			icon, words, _ := strings.Cut(line, " ")
			out = append(out, emojiEntry{icon, fold(words), group.key})
		}
	}
	return out
}()

func emojiMatches(query string) []emojiEntry {
	q := fold(strings.TrimSpace(query))
	if q == "" {
		return emojiCatalog
	}
	type ranked struct {
		e           emojiEntry
		tier, place int
	}
	var hits []ranked
	for _, e := range emojiCatalog {
		best := ranked{e, 4, 0}
		for i, w := range strings.Fields(e.keywords) {
			tier := 4
			switch {
			case w == q:
				tier = 0
			case strings.HasPrefix(w, q):
				tier = 1
			case strings.Contains(w, q):
				tier = 2
			}
			if tier < best.tier {
				best = ranked{e, tier, i}
			}
		}
		if e.icon == q {
			best = ranked{e, -1, 0}
		}
		if best.tier < 4 {
			hits = append(hits, best)
		}
	}
	slices.SortStableFunc(hits, func(a, b ranked) int {
		if a.tier != b.tier {
			return a.tier - b.tier
		}
		return a.place - b.place
	})
	out := make([]emojiEntry, len(hits))
	for i, h := range hits {
		out[i] = h.e
	}
	return out
}

func (m *Model) rememberEmoji(icon string) {
	recent := slices.DeleteFunc(m.recent, func(e string) bool { return e == icon })
	m.recent = append([]string{icon}, recent[:min(11, len(recent))]...)
}

func (m *Model) reactionItem(v wacli.Message, icon string) item {
	jid := m.chat.JID
	mine := slices.ContainsFunc(v.Reactions, func(rx wacli.Reaction) bool {
		return rx.FromMe && strings.TrimSuffix(rx.Emoji, "️") == strings.TrimSuffix(icon, "️")
	})
	return item{label: icon, chosen: mine, run: func(m *Model) {
		emoji := icon
		if mine {
			emoji = ""
		} else {
			m.rememberEmoji(icon)
		}
		m.operation(i18n.T("ui.reactFailed"), func(ctx context.Context, b wacli.Backend) error {
			return b.SendReaction(ctx, jid, v.ID, v.SenderJID, emoji)
		})
	}}
}

func (m *Model) emojiPanel(react bool) {
	m.show(panel{kind: "emoji", title: i18n.T("ui.emoji.title"), react: react})
	m.fillEmoji()
}
func (m *Model) fillEmoji() {
	p := &m.popup
	p.items = nil
	v := m.current()
	add := func(icon, group string) {
		it := item{label: icon, run: func(m *Model) {
			m.setFocus(box)
			m.insert(icon)
			m.rememberEmoji(icon)
		}}
		if p.react {
			it = m.reactionItem(v, icon)
		}
		it.section = group
		p.items = append(p.items, it)
	}
	if p.query == "" {
		for _, icon := range m.recent {
			add(icon, "ui.emoji.recent")
		}
	}
	for _, e := range emojiMatches(p.query) {
		section := e.category
		if p.query != "" {
			section = "ui.emoji.results"
		}
		add(e.icon, section)
	}
}

type emojiRow struct {
	start, end int
	heading    string
}

func (m *Model) emojiRows() (rect, []emojiRow) {
	w := max(1, min(52, m.w-2))
	cols := max(1, (w-4)/4)
	items := m.popup.items
	var rows []emojiRow
	for i := 0; i < len(items); {
		group := items[i].section
		rows = append(rows, emojiRow{i, i, group})
		for i < len(items) && items[i].section == group {
			start := i
			for i < len(items) && i < start+cols && items[i].section == group {
				i++
			}
			rows = append(rows, emojiRow{start, i, ""})
		}
	}
	h := max(1, min(m.h-2, max(1, len(rows))+4, 22))
	return rect{(m.w - w) / 2, min((m.h-h)/2+m.panelShift(), m.h-h), w, h}, rows
}

func (m *Model) moveEmoji(dir int, category bool) {
	_, rows := m.emojiRows()
	p := &m.popup
	i := slices.IndexFunc(rows, func(r emojiRow) bool { return p.pos >= r.start && p.pos < r.end })
	if i < 0 {
		return
	}
	col := p.pos - rows[i].start
	for n := 1; n <= len(rows); n++ {
		row := rows[(i+len(rows)+dir*n)%len(rows)]
		if category {
			if row.heading != "" && row.heading != p.items[p.pos].section {
				p.pos = row.start
				return
			}
		} else if row.heading == "" {
			p.pos = min(row.start+col, row.end-1)
			return
		}
	}
}

func (m *Model) drawEmoji() {
	p, s, t := &m.popup, m.canvas, m.t
	r, rows := m.emojiRows()
	m.panelBase(r)
	s.put(r.x+2, r.y+1, cut(p.title, r.w-6), t.text, t.panel, true)
	m.button(r.right()-3, r.y+1, "×", t.muted, t.panel, "dismiss")
	s.put(r.x+2, r.y+2, cut("› "+single(p.query)+"▏", r.w-4), t.amber, t.panel, false)
	if len(rows) == 0 {
		s.center(r, r.y+3, i18n.T("ui.noResults"), t.muted, t.panel)
		return
	}
	at := slices.IndexFunc(rows, func(row emojiRow) bool { return p.pos >= row.start && p.pos < row.end })
	height := max(1, r.h-4)
	start := clamp(at-height+2, len(rows)-height)
	for j, row := range rows[start:min(start+height, len(rows))] {
		y := r.y + 3 + j
		if row.heading != "" {
			s.put(r.x+2, y, cut(i18n.T(row.heading), r.w-4), t.green, t.panel, true)
			continue
		}
		for i := row.start; i < row.end; i++ {
			a := rect{r.x + 2 + (i-row.start)*4, y, 4, 1}
			bg := t.panel
			if p.items[i].chosen {
				bg = t.green
			}
			if i == p.pos {
				bg = t.amber
			}
			s.fill(a, bg)
			s.center(a, y, p.items[i].label, t.text, bg)
			s.mark(a, "option", "", i)
		}
	}
}
