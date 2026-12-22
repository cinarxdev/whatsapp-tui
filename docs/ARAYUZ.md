# Arayüz tanımı (internal/tui)

WhatsApp TUI, Go ve Bubble Tea ile çalışan iki dilli bir terminal istemcisidir. [120×36 yerleşim örneği](tasarim.png) temel görünümü gösterir.

## İlk kullanım ve dil

Ayar dosyası yoksa karşılama paneli açılır. ← ve → ile dil değişir. Enter veya Esc ile devam edilir ve seçim kaydedilir. Panelde fare, ↑ ile mesaj seçimi, `i`, Ctrl+K ve F2 tanıtılır.

F2’de **Dil** satırı Sistem, Türkçe ve English arasında geçiş yapar. Sistem seçeneği ortam değişkenlerini ve sistem dilini izler. Dil değişikliği açık panelde, tarihlerde, sayaçlarda ve baloncuklarda hemen görünür. Arayüz metinleri `internal/i18n/ui.go` içinde Türkçe ve İngilizce olarak bulunur. Kişilerin adları ile mesaj içerikleri çevrilmez.

F1 yardımında Gezinme, Mesajlar, Gönderme, Medya ve Sohbetler bölümleri bulunur. Yazmaya başlayınca bölüm adı, kısayol veya açıklamaya göre sonuçlar süzülür. Türkçe harfler klavyede yoksa örneğin “gonderme” yazılabilir. ↑ ve ↓ ile gezinilir, Esc ile çıkılır.

## Görünüm kuralları
- Çerçeve/kutu çizgisi yok. Alanlar zemin tonuyla ayrılır. Kayan ışık, dalga süsü, parlayan başlık, sürekli dönen dekor YOK. Hareket yalnız gerçek bir iş sürerken var (indirme, gönderme, çalma, kayıt, yazıyor).
- Başlık üstü rozet, yanıp sönen yeşil "canlı" nokta, ortası noktalı "a · b · c" dizileri kullanma. Öğeleri boşlukla ayır.
- Tek vurgu rengi kehribar (seçim, odak, kısayol harfi). Yeşil: okunmamış, çalan ses, gönder. Mavi: okundu tiki. Grup üyelerinin adları JID'den türeyen 6 sakin renkten biri.
- Palet (koyu): zemin #101413, yan #161B1A, alan/gelen #222927, giden #1F4A3D, giden seçili #2A6351, gelen seçili #2F3936, metin #E9EDEA, soluk #95A19C, sönük #66716D, yeşil #4CC38A, kehribar #F2B84B, mavi #6CB6E8, hata #E5786D. Temalar `theme.go` içinde tek struct: koyu, gece (tam siyah zemin), acik (gerçekten okunur açık tema), dracula, catppuccin, tokyonight, nord, gruvbox. Ayarlarda Tema satırı bu sırayla döner.
- Baloncuk: dolgu zeminli, üst ve alt satırında `▄` / `▀` yarım bloklarla yarım satır pay. Giden sağda, gelen solda. Aynı kişinin 5 dakika içindeki ardışık mesajları gruplanır, ad yalnız ilkinde ve yalnız gruplarda yazar. Saat ve tik baloncuğun son satırında sağda; metnin son satırına sığıyorsa aynı satırda. Baloncuk genişliği içeriğe göre, en çok alanın %72'si ve 76 hücre.
- Gün ayırıcı ortada sönük: Bugün, Dün, 14 Aralık Pazartesi. İngilizcede Today, Yesterday ve Monday, December 14 biçimleri kullanılır.
- Yanıtlanan mesaj (Quote) baloncuğun içinde, solunda ince çubuk, en çok 2 satır. Üstüne tıklayınca ya da `q` ile o mesaja gider ve kısa süre vurgular.
- Tepkiler baloncuğun alt satırında emojiye göre gruplanır. Kendi tepkin açık zemin ve kalın kehribar yazıyla ayrılır. O emojiyi yalnız sen kullandıysan `❤️ Sen` yazar. Ayrıntı şeridinde önce `Sen ❤️` görünür. Eski tepkiler yalnız bu program açıkken verilenlerse görünür.
- Metin seçilen dile uyar. Kısa, gündelik. Hata metni ne olduğunu ve ne yapılacağını söyler.
- Genişlik ölçümü her yerde hücre tabanlı (lipgloss.Width / ansi paketleri). Rune sayma yok. Emoji, ZWJ emoji, uzun link, boş ad, 60 karakterlik ad bozmamalı. Dışarıdan gelen metindeki kontrol karakterleri ve ANSI kaçışları temizlenir (güvenlik: mesaj terminali yönetememeli).
- 80x24'te de kullanılabilir. 76 sütunun altında tek sütun: liste ya da sohbet, Esc ile geri. Hiçbir satır genişliği, hiçbir kare yüksekliği aşmaz.

## Mesaj biçimlendirmesi

- Kelime sınırındaki `*kalın*`, `_italik_` ve `~üstü çizili~` işaretleri görünümde kaldırılır. `2*3*4` olduğu gibi kalır. Aynı metnin içinde ikinci bir biçim ayrıştırılmaz.
- Bir ters tırnak çifti satır içi kodu, üçlü ters tırnaklar çok satırlı kodu belirler. Kodun arka planı farklıdır. Girintiler ve kod içindeki işaretler korunur.
- Satır başında `> ` alıntı çubuğu, `- ` madde işareti, `1. ` numaralı liste oluşturur. Devam satırları metinle hizalanır.
- HTTP ve HTTPS adresleri mavi, altı çizili OSC 8 bağlantılarıdır. Satıra sığmayan adresin her parçası tam adresi açar. Terminalin bağlantı desteğine göre Ctrl+tıklama gerekebilir. Seçili mesajda Enter ilk bağlantıyı açar.
- Etiketlenen adlar kalın ve gönderenin üye renginde görünür. Biçimlendirme kopyalanan veya gönderilen özgün metni değiştirmez.

## Yerleşim
- Sol: sekmeler (Tümü, Okunmamış, Kişiler, Gruplar, Kanallar, Arşiv. Yer daralınca Okunmamış aramanın üstüne, diğer sığmayan sekmeler Diğer menüsüne geçer), arama alanı, sohbet listesi (2 satır, yer varsa 1 boşluk). Seçili satır dolgu ve solda ince kehribar çubuk. Okunmamış: kalın ad, yeşil sayı. Sabit ve sessiz işaretleri küçük. Altta "F2 Ayarlar  F1 Yardım" tıklanır.
- Sağ üst: ad, altında değil yanında durum (yazıyor…, çevrimiçi, son görülme 14.20, 6 kişi), sağda tıklanır "Ara" "Bilgi".
- Yazı kutusu: çok satırlı (Enter gönderir, Alt+Enter ya da Ctrl+J yeni satır, 1 ile 6 satır arası büyür), solda tıklanır "＋" (dosya), sağda "Ses" / metin varken "Gönder". Üstünde yanıt/düzenleme/ek şeridi.
- En altta tek satır, bağlama göre en çok 5 kısayol (ayar: ShowHints). Kısa bildirim (toast) bu satırda, 3 sn sonra kaybolur, hata 6 sn.
- Yukarı kaydırılmışken yeni mesaj gelirse sohbet yerinden oynamaz; altta tıklanır "↓ 3 yeni mesaj" çıkar.

## Yan yana sohbetler

Listede bir sohbete sağ tıklayıp **Yan yana aç** seçeneğini seçin veya seçili satırda `|` tuşuna basın. Ctrl+K ile de sohbetin adını arayıp yan yana açabilirsiniz. Yeni sohbet sağa eklenir. Zaten açıksa o bölmeye geçilir. Üç bölme doluysa yeni sohbet etkin bölmenin yerini alır.

Bölmeye tıklayarak, Alt+← / Alt+→ veya Alt+1 / Alt+2 / Alt+3 ile geçiş yapın. Her sohbetin taslağı, seçili mesajı ve kaydırma konumu korunur. Ctrl+W veya başlıktaki × etkin bölmeyi kapatır. Son sohbet açık kalır.

Ctrl+B veya sol üstteki ≡ sohbet listesini gizler ya da gösterir. Bu tercih kaydedilir. Yer daralınca liste kendiliğinden gizlenir. Her bölme için en az 38 sütun gerekir. Pencere küçülürse etkin sohbet açık kalır. Çıkışta yan yana açık sohbetler ve etkin bölme bu hesap için kaydedilir. Yeniden açılış ve oklarla önizleme görüldü bilgisi göndermez.

## Sekmeler, profiller ve hareket
- Sekme adının yanında okunmamış mesaj toplamı görünür. Sayısız okunmamış sohbet bir mesaj sayılır. Tümü arşivi dışarıda bırakır. Diğer, menüye taşınan sekmelerin toplamını gösterir. Sıfır olan sayılar gizlenir.
- Listede ve üç satırlık başlıkta avatar 4×2 hücre kaplar. Grup sohbetinde her gönderici dizisinin ilk gelen baloncuğunda avatar bulunur. Ardışık baloncuklar aynı hizada kalır. Fotoğraf gelene kadar veya yoksa renkli kutuda baş harfler görünür.
- Başlıktaki ada, avatara ya da Bilgi düğmesine tıklayınca profil açılır. Grup içindeki mesaja ait avatar göndericinin profilini açar. Üyeler oklarla veya tekerlekle kaydırılır. Esc ya da dışarıya tıklama profili kapatır.
- Profil fotoğrafları yalnız ekrandaki kişiler ve sohbetler için alınır. İki istek aynı anda çalışabilir. Gizli fotoğraf tekrar istenmez. Geçici hatalarda bekleme süresi artırılarak yeniden denenir. Boyut değişince yerel dosyadan yeni kare çizilir.
- F2’de Profil fotoğrafları ve Animasyonlar başlangıçta açıktır. Geçişler en fazla 300 ms sürer. Bekleyen mesajın saati ve yazıyor göstergesi durum sürdükçe hareket eder. Seçim, kaydırma ve yazma anlıktır.

## Odak modeli (basit tut)
Üç yer: liste, yazı kutusu, mesaj seçimi.
- Listede ↑↓ yalnız seçimi taşır ve sohbeti ÖNİZLER. Enter ya da tıklama sohbeti AÇAR ve yazı kutusuna geçer. Yazmaya başlamak da listede arama yapar.
- Boş yazı kutusunda ↑ son görünen mesajı seçer. Dolu kutuda ↑ imleci oynatır. Seçimde son mesajdan aşağı inince kutuya döner. Esc: şerit/menü → seçim → kutu → liste.
- Tab ve Shift+Tab bu üç yer arasında dolaşır.
- Mesaj seçiliyken: Enter asıl iş (ses çal, fotoğraf/video aç, belge indir/aç, link aç, metinde eylem menüsü), y yanıtla, x tepki, f ilet, c kopyala, e düzenle, d sil, i kim tepki verdi/okudu, o varsayılan programda aç, s farklı kaydet (DownloadFolder), Home/End, PgUp/PgDn, g/G.
- Her yerde: Ctrl+K hızlı geçiş (sohbet + komut arar; bütün özellikler buradan bulunur), Ctrl+F bu sohbette ara, Ctrl+O dosya seç, Alt+V (ve Ctrl+V gelirse) panodaki resim/dosya, Ctrl+R ses kaydı, F1 yardım, F2 ayarlar, Ctrl+C çıkış.
- Sohbet işlemleri (sabitle, sessiz, arşivle, okunmadı say, bilgi, eski mesajları çek) listede sağ tık menüsünde, listede Alt+harf ile ve Ctrl+K'de.
- Eski slash komutları çalışmaya devam eder: /dosya /anket /konum /yeni /ara /gecmis /bilgi /aramalar /yildizli /yardim. Kutuya "/" yazınca üstünde tamamlayan küçük liste çıkar.

## Emoji, etiketler ve taslaklar

- Yazı kutusunda iki noktanın ardından en az iki harf girildiğinde öneriler açılır. `:gul`, `:kalp`, `:smile` ve `:fire` iki dilde de çalışır. ↑ ve ↓ ile öneri seçilir. Tab, Enter veya tıklama öneriyi ekler. Esc yazılanı koruyarak şeridi kapatır.
- Ctrl+E aranabilir emoji ızgarasını açar. Son kullanılanlar oturum boyunca üstte görünür. Tab ve Shift+Tab kategori değiştirir. Oklar, tekerlek veya fareyle gezinilir. Enter ya da tıklama seçer. Tepki menüsündeki + aynı ızgarayı tepki vermek için açar.
- Grup mesajında `@` ve en az bir harf üye önerilerini açar. Aynı isimli üyeler numaralarından ayırt edilebilir. Seçince kutuya `@Ad ` eklenir. Hemen ardından Backspace etiketi tek seferde kaldırır. Yalnız seçilmiş adlar gönderimde `@numara` biçimine çevrilir. Tam JID’ler `SendText` çağrısına eklenir. Dosya açıklamaları ve mevcut mesaj düzenlemeleri düz metindir.
- Gönderilmeyen metin, seçili etiketlerin konum ve kimlikleriyle birlikte ayarların yanındaki `drafts.json` dosyasına yazılır. Dosya yereldir ve düz metin içerir. Bağlı hesap kimliği varsa taslaklar hesap ve sohbet kimliğine göre ayrılır. Ekler, yanıtlanan mesajlar ve düzenleme oturumu dosyaya girmez. Yazmalar en fazla saniyede bir yapılır. Kapanırken bekleyen değişiklikler kaydedilir. Sohbet önizlemesinde kehribar **Taslak:** etiketi görünür.
- İngilizce komutlar `/file`, `/poll`, `/location`, `/new`, `/search`, `/history`, `/info`, `/calls`, `/starred` ve `/help` olarak kullanılabilir. İki dilin komutları da her zaman tanınır.

## Fare
- Sol tık: sohbet aç, mesaj seç, düğmeler, sekmeler, çipler, ses oynat/duraklat, dalga formunda atla, fotoğraf aç. Boşluğa tık seçimi bırakır.
- Çift tık mesaja: yanıtla. Sağ tık: imlecin yanında eylem menüsü (mesajda ya da sohbette). Menü tıklanır, okla gezilir, ekrandan taşmaz.
- Tekerlek fare neredeyse orayı kaydırır; seçimi ve odağı değiştirmez. Üzerine gelme vurgusu (WithMouseAllMotion main.go'da açık).
- İsabet testi: çizim sırasında kaydedilen dikdörtgenlerden yapılır. Çizim ve isabet hesabı iki ayrı yerde tekrar edilmez; eski hatanın sebebi buydu.

## Medya
- Sixel destekleyen terminallerde tam renkli resim, diğerlerinde yarım bloklarla önizleme gösterilir. Fotoğraf ve çıkartma baloncuğun içinde çizilir (`media.RenderImage`, en çok 44x14; çıkartma 20x8). AutoPhotos açıksa yalnız ekrana girenler, aynı anda en çok 2 indirme. Kapalıysa "Fotoğraf, açmak için tıkla". Enter/tık: sohbet alanını kaplayan büyük görünüm, ← → ile sohbetteki önceki/sonraki fotoğraf, Esc kapatır.
- Video ve GIF baloncuğun içinde oynar (`media.StartVideo`), ilk kare küçük resim olarak durur.
- Her indirmenin durumu mesaj kimliğine bağlı bir map'te: boş, indiriliyor, hazır, hata ("İndirilemedi, yeniden denemek için tıkla"). Mesaj listesi yenilenince durum kaybolmaz.
- Belge: ad, boyut, "İndir" → "İndiriliyor…" → "Aç".
- Çizilmiş kareler önbelleklenir (path+boyut+zemin). Baloncuk satırları da önbelleklenir; 500 mesajlık sohbette ok tuşu anlık olmalı.

## Gönderme
- Ek şeridi: Ctrl+O (`media.PickFiles`), Alt+V (`media.ClipboardFiles`), terminale sürükleyip bırakma (bubbletea Paste olayı → `media.DroppedFiles`), `/dosya yol`. Seçilen dosyalar yazı kutusunun üstünde ad, tür, boyut ve fotoğrafta küçük önizleme ile görünür; × ile tek tek çıkarılır; kutudaki metin açıklama olur; Enter gönderir. Enter'dan önce hiçbir şey gitmez. "Dosya olarak gönder" seçeneği (sıkıştırmasız).
- Mesaj hemen TickPending olarak görünür, hata olursa TickFailed ve "Gönderilemedi, yeniden dene". Bir mesaj giderken yenisini yazmak engellenmez; aynı sohbete gönderimler sırayla gider. Hata olan metin kaybolmaz.
- Ses kaydı: Ctrl+R ya da "Ses". Kutunun yerinde süre, canlı dalga (`Recorder.Levels`), Enter gönder, Esc iptal. OutgoingFile{Voice:true}.
- Tepki seçici: baloncuğun yanında tek satır 👍 ❤️ 😂 😮 😢 🙏 🔥 ve "+" (emoji ızgarası). 1-7 tuşları, tıklama. Kendi tepkisi vurgulu, tekrar basınca kalkar.
- Silme iki seçenek sorar: herkesten (yalnız kendi mesajı), benden. Varsayılan seçili düğme Vazgeç.

## Okunmamışlar ve masaüstü bildirimleri

- Sohbet açıldığında ilk okunmamış iletinin üstünde sayılı bir ayırıcı görünür. Görünüm o satırdan başlar. Daha az içerik varsa son mesaj da görünür. Okunmamış mesaj yoksa sohbet en alttan açılır.
- Liste odağında ← ve → sekmeler arasında geçer. Okunmamış filtresinin sayısı arşiv dışındaki okunmamış mesajların toplamıdır. Sohbet okundu olduğunda listeden düşse bile açık konuşma değişmez. Alt+↑ ve Alt+↓ önceki veya sonraki okunmamış sohbeti açar. Arşivdeyken arşiv içinde gezinilir.
- **Masaüstü bildirimi** açıksa başka bir sohbetteyken veya terminal odağı kaybetmişken gelen mesaj için bildirim gösterilir. Sessize alınmış sohbetler, kendi mesajların ve ilk yükleme bildirim üretmez. Aynı sohbet için iki bildirim arasında en az beş saniye vardır.
- Başlık bire bir konuşmalarda sohbet adı, gruplarda “Ad @ Grup” olur. **Bildirimde mesaj metni** kapanınca içerik yerine “Yeni mesaj” görünür. Sistem bildirim hataları arayüzü kesintiye uğratmaz. Terminal zili ayrı bir ayardır.

## Görüldü bilgisi
- `MarkRead(chat, receipts)` yalnız sohbet BİLEREK açılınca (Enter, tıklama, Ctrl+K'den geçiş) ve sohbet açıkken yeni mesaj gelince, en az bir okunmamış varsa çağrılır. Okla önizleme ve program açılışındaki ilk sohbet ASLA çağırmaz.
- receipts = settings.ReadReceipts. Kapalıysa yalnız kendi okunmamış sayısı temizlenir, karşı tarafa bir şey gitmez.
- Terminal odağı kaybolmuşsa (bubbletea FocusMsg/BlurMsg) yeni mesaj için çağrılmaz, odak dönünce çağrılır.
- TypingStatus kapalıysa SendTyping çağrılmaz.

## Ayarlar (F2)
Sağdan ya da ortada sade bir panel; her satır ad, kısa açıklama, açık/kapalı. Enter, boşluk ya da tıklama değiştirir, hemen kaydeder (`settings.Save`), hemen uygulanır. Alanlar `internal/settings`.

## Veri
- `wacli.Backend` tek kaynak. Hiçbir çağrı Update içinde beklenmez, hepsi tea.Cmd ve zaman aşımıyla.
- EventChanged sık gelir: 150 ms birleştir, aynı anda tek ListChats ve tek ListMessages uçuşta olsun, uçuştayken gelirse bitince bir kez daha.
- Yenileme seçimi ID ile korur (indeksle değil), kaydırma konumunu ekrandaki ilk mesaja göre korur. İçerik değişmediyse yeniden çizme.
- Yukarı sınıra gelince limit artırılarak eski mesajlar yüklenir, görüntü zıplamaz. Yerelde bitince "Daha eski mesajları telefondan çek" satırı (BackfillHistory).
- Ticker yalnız bir animasyon varken çalışır; boştayken CPU kullanımı sıfıra yakın olmalı.
- Giriş yapılmamışsa sade bir ekran: Enter QR ile bağlanır (`AuthCmd` + tea.ExecProcess).

## Kod
- Paket `internal/tui`. Dosyalar işe göre bölünür (model, update/keys, mouse, layout+hit, sidebar, chatview, bubble, composer, strip, overlays, media, theme, text). Tek dosya 600 satırı geçmesin.
- `func New(b wacli.Backend, s settings.Settings) *Model` (`tea.Model`), `func (m *Model) Cleanup()` ses, video, kayıt ve senkronu kapatır.
- Yorum az ve nedeni anlatır. Ölü kod, kullanılmayan alan yok.
- Testler `internal/tui/*_test.go`, `internal/demo` ile. En az: tıklanan satırdaki mesaj seçiliyor (her görünen mesajın her satırı için), okla gezerken kenara kadar YOffset değişmiyor, önizleme MarkRead çağırmıyor, açma çağırıyor, ayar kapalıyken receipts=false, yenileme seçimi koruyor, 60x18 / 80x24 / 120x36 / 200x60'ta her kare tam boyutta, ANSI enjeksiyonu temizleniyor, sesin tıklayınca baloncukta çalma durumuna geçmesi, ek gönderme Enter'a kadar SendFile çağırmıyor.

## Kaçan mesajlar ve arka plan senkronu
- WhatsApp sunucusu bekleyen mesajları tek tek verir. 20 veya daha fazla mesaj varsa ipucu satırında "Kaçan mesajlar alınıyor 500 / 1865 · ~3 dk" görünür; bildirimler ("toast") önceliklidir.
- Bu sırada ekran 1,5 saniyede bir yenilenir, masaüstü bildirimi gönderilmez; bitince tek satır özet çıkar.
- F2 → Arka plan senkronu (varsayılan kapalı, yalnız Windows): zamanlanmış görev 15 dakikada bir penceresiz `watui --sync` çalıştırır. Çevrimiçi göstermez, görüldü göndermez. watui açıksa hiçbir şey yapmaz.
