package transport

import (
	"encoding/json"
	"testing"

	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRichParagraphs(t *testing.T) {
	assert.Equal(t, "<p>a<br>b</p><p>c &amp; d</p>", richParagraphs("a\nb\n\nc & d"))
	assert.Equal(t, "", richParagraphs(""))
}

func TestRichPagesHTML(t *testing.T) {
	cached := map[int]string{12: "FID12", 13: "FID13"}

	body, media, ok := richPagesHTML([]int{12, 13}, cached, true, "12-13 · Сура", "Сколько?")

	require.True(t, ok)
	assert.Equal(t, "<p>12-13 · Сура</p>"+
		"<tg-slideshow>"+
		`<img src="tg://photo?id=p12"/>`+
		`<img src="tg://photo?id=p13"/>`+
		"</tg-slideshow>"+
		"<p>Сколько?</p>", body)
	require.Len(t, media, 2)
	assert.Equal(t, richMedia{ID: "p12", Media: richFile{Type: "photo", Media: "FID12"}}, media[0])

	body, _, ok = richPagesHTML([]int{12}, cached, true, "", "")
	require.True(t, ok)
	assert.Equal(t, `<img src="tg://photo?id=p12"/>`, body, "a single page needs no slideshow")

	body, media, ok = richPagesHTML([]int{12}, cached, false, "", "")
	require.True(t, ok)
	assert.Equal(t, `<tg-document src="tg://document?id=p12"></tg-document>`, body)
	assert.Equal(t, "document", media[0].Media.Type)

	_, _, ok = richPagesHTML([]int{12, 14}, cached, true, "", "")
	assert.False(t, ok, "a page without a cached file_id cannot go into a rich message")
}

func TestRichParams_SerialisesRichMessageAndMarkup(t *testing.T) {
	h := &Handler{}
	p, err := h.richParams(42, "<p>x</p>", []richMedia{richPageMedia("p1", "F", false)}, noButtons(), true)
	require.NoError(t, err)

	assert.Equal(t, "42", p["chat_id"])
	assert.Equal(t, "true", p["disable_notification"])
	assert.JSONEq(t, `{"html":"<p>x</p>","media":[{"id":"p1","media":{"type":"document","media":"F"}}]}`, p["rich_message"])
	assert.JSONEq(t, `{"inline_keyboard":[]}`, p["reply_markup"])
}

func TestCreateMainKeyboard_SettingsIsWebApp(t *testing.T) {
	h := &Handler{localizationService: localization.NewService(), miniAppURL: "https://app.example"}

	raw, err := json.Marshal(h.createMainKeyboard("ru"))
	require.NoError(t, err)

	assert.JSONEq(t, `{"keyboard":[[{"text":"📖 Читать"},{"text":"📊 Статистика"}],[{"text":"⚙️ Настройки","web_app":{"url":"https://app.example"}}]],"resize_keyboard":true}`, string(raw))

	h.miniAppURL = ""
	assert.Len(t, h.createMainKeyboard("ru").Keyboard, 1, "no Mini App URL, no Settings row")
}

func TestRichTable_AndPlainTable(t *testing.T) {
	rows := []tableRow{{"Прочитано", "9 страниц"}, {"Серия", "6 дней"}}

	assert.Equal(t, "<table compact><tr><td>Прочитано</td><td><b>9 страниц</b></td></tr><tr><td>Серия</td><td><b>6 дней</b></td></tr></table>", richTable(rows))
	assert.Equal(t, "Прочитано: <b>9 страниц</b>\nСерия: <b>6 дней</b>", plainTable(rows))
}
