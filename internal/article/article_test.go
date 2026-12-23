package article

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	p := func(text string) Block { return Block{Kind: Paragraph, Text: text} }
	img := func(src, caption string) Block { return Block{Kind: Image, Src: src, Text: caption} }

	tests := []struct {
		name      string
		in        string
		wantTitle string
		want      []Block
	}{
		{"empty", "", "", nil},
		{
			"title and paragraph",
			`<div class="article"><h1 class="x">Заголовок<span><svg><path d="M7"/></svg></span></h1><p class="y">Текст</p></div>`,
			"Заголовок", []Block{p("Текст")},
		},
		{"html whitespace collapsed", "<p>  раз\n   два  </p>", "", []Block{p("раз два")}},
		{"entities decoded, then escaped", `<p>&quot;кек&quot; &amp; &lt;3</p>`, "", []Block{p(`"кек" \& \<3`)}},
		{"markdown escaped", "<p>2*2 и snake_case</p>", "", []Block{p(`2\*2 и snake\_case`)}},
		{"empty paragraphs dropped", "<p> </p><p></p><p>x</p>", "", []Block{p("x")}},
		{"br is a line break", "<p>раз<br/>  два</p>", "", []Block{p("раз\nдва")}},
		{"strong", "<p>Это <strong>важно</strong>!</p>", "", []Block{p(`Это **важно**\!`)}},
		{"strong keeps spaces outside", `<p>В конце. <strong class="">Думать </strong>надо</p>`, "", []Block{p(`В конце\. **Думать** надо`)}},
		{"italic", "<p><em>тихо</em></p>", "", []Block{p("*тихо*")}},
		{"empty strong dropped", "<p>a<strong> </strong>b</p>", "", []Block{p("a b")}},
		{"link", `<p>см. <a href="https://e.com/a_(b)">сюда</a></p>`, "", []Block{p(`см\. [сюда](https://e.com/a_%28b%29)`)}},
		{"relative vk link", `<p><a href="/@some-page">статья</a></p>`, "", []Block{p("[статья](https://vk.com/@some-page)")}},
		{"bare url is an autolink", "<p>сайт https://e.com/a_b</p>", "", []Block{p("сайт <https://e.com/a_b>")}},
		{"url as link text is not an autolink", `<p><a href="https://e.com">https://e.com</a></p>`, "", []Block{p(`[https://e\.com](https://e.com)`)}},
		{"url in caption is not an autolink", `<figure><img src="a.jpg"/><figcaption>фото: https://e.com</figcaption></figure>`, "", []Block{img("a.jpg", `фото: https://e\.com`)}},
		{"link without href is text", `<p><a>просто</a></p>`, "", []Block{p("просто")}},
		{
			"figure with empty caption",
			`<figure><div><img src="article_0_img_0.jpg" alt="x"/></div><figcaption data-captions="[&quot;&quot;]"></figcaption></figure>`,
			"", []Block{img("article_0_img_0.jpg", "")},
		},
		{
			"figure with caption",
			`<figure><img src="article_0_img_1.jpg"/><figcaption>Подпись_1</figcaption></figure>`,
			"", []Block{img("article_0_img_1.jpg", `Подпись\_1`)},
		},
		{
			"image inside paragraph splits it",
			`<p>до<img src="a.jpg"/>после</p>`,
			"", []Block{p("до"), img("a.jpg", ""), p("после")},
		},
		{"subheading", "<h1>T</h1><h2>Часть 1</h2><h3>1.1</h3>", "T", []Block{
			{Kind: Heading, Level: 2, Text: "Часть 1"},
			{Kind: Heading, Level: 3, Text: `1\.1`}, // escaped like a list marker, still shows as "1.1"
		}},
		{"second h1 is a heading", "<h1>T</h1><h1>Ещё</h1>", "T", []Block{{Kind: Heading, Level: 1, Text: "Ещё"}}},
		{"numbered paragraph is not a list", "<p>1) Первое</p><p>2. Второе</p>", "", []Block{p(`1\) Первое`), p(`2\. Второе`)}},
		{"list items", "<ul><li>раз</li><li>два</li></ul>", "", []Block{{Kind: ListItem, Text: "раз"}, {Kind: ListItem, Text: "два"}}},
		{"text outside blocks dropped", "<div>мусор<p>x</p></div>", "", []Block{p("x")}},
		{"unclosed paragraph", "<p>раз<p>два", "", []Block{p("раз"), p("два")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(strings.NewReader(tt.in))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if got.Title != tt.wantTitle {
				t.Errorf("title = %q, want %q", got.Title, tt.wantTitle)
			}
			if !reflect.DeepEqual(got.Blocks, tt.want) {
				t.Errorf("blocks\n got  %#v\n want %#v", got.Blocks, tt.want)
			}
		})
	}
}

func TestParseBadImage(t *testing.T) {
	for _, in := range []string{
		`<img src="../secret.jpg"/>`,
		`<img src="dir/a.jpg"/>`,
		`<img/>`,
	} {
		if _, err := Parse(strings.NewReader(in)); err == nil {
			t.Errorf("Parse(%q): want error", in)
		}
	}
}

// TestParseExport runs the parser on a file laid out like a real VK export:
// classes, anchor icon in the title, figure wrappers, data-captions.
func TestParseExport(t *testing.T) {
	f, err := os.Open("testdata/article_0.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	a, err := Parse(f)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := Article{
		Title: "Тестовая статья",
		Blocks: []Block{
			{Kind: Paragraph, Text: `Первый абзац: «кавычки» и snake\_case\.`},
			{Kind: Image, Src: "article_0_img_0.jpg"},
			{Kind: Paragraph, Text: "Строка до переноса\n" + `строка после\.`},
			{Kind: Paragraph, Text: `В конце\. **Это важно**`},
		},
	}
	if !reflect.DeepEqual(a, want) {
		t.Errorf("Parse\n got  %#v\n want %#v", a, want)
	}
}
