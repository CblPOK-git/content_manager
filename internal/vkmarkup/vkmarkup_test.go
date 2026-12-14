package vkmarkup

import "testing"

func TestToPlain(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"no markup", "просто текст", "просто текст"},

		// blur
		{"single blur", "ну ты [#blur|долбоеб|&$!#%&$] конечно", "ну ты долбоеб конечно"},
		{"blur at start", "[#blur|БЛЯТЬ|&$!#%] опять", "БЛЯТЬ опять"},
		{"blur at end", "это [#blur|хуйня|&$!#%]", "это хуйня"},
		{"two blurs", "[#blur|раз|***] и [#blur|два|***]", "раз и два"},
		{"adjacent blurs", "[#blur|a|*][#blur|b|*]", "ab"},
		{"multiline", "строка\n[#blur|заебала|&$!#%&$]\nещё", "строка\nзаебала\nещё"},
		{"unclosed blur left as is", "[#blur|слово|замена", "[#blur|слово|замена"},

		// alias
		{"alias with text", "[#alias|Подать заявку|https://example.com/form]", "Подать заявку https://example.com/form"},
		{"alias text is the url", "[#alias|vk.com/wall-1_100|http://vk.com/wall-1_100]", "http://vk.com/wall-1_100"},
		{"alias text is the url with slash", "[#alias|t.me/example/|https://t.me/example]", "https://t.me/example"},
		{"alias text cut with dots", "[#alias|vk.com/app1000_-20000...|https://vk.com/app1000_-2000001#s=1&force=1]", "https://vk.com/app1000_-2000001#s=1&force=1"},
		{"alias text cut with ellipsis char", "[#alias|vk.com/wall-1_10…|https://vk.com/wall-1_100]", "https://vk.com/wall-1_100"},
		{"alias with dots but other address", "[#alias|Читать далее...|https://vk.com/wall-1_100]", "Читать далее... https://vk.com/wall-1_100"},
		{"alias url with query", "смотри [#alias|тут|https://vk.com/app1#s=6&force=1]!", "смотри тут https://vk.com/app1#s=6&force=1!"},

		// mentions
		{"group mention", "спасибо [club100|Группа]", "спасибо Группа"},
		{"public mention", "[public1|Паблик]", "Паблик"},
		{"user mention", "передаём привет [id100|Ивану]", "передаём привет Ивану"},
		{"mention with spaces and symbols", "[club200|Раз два&Three]", "Раз два&Three"},

		// address
		{"address link", `[vk.com/some_page|"Some Page"]`, `"Some Page" vk.com/some_page`},
		{"address with scheme", "[https://example.com|сайт]", "сайт https://example.com"},

		// not markup
		{"plain brackets untouched", "массив [1|2] и [#blurry]", "массив [1|2] и [#blurry]"},
		{"bracket text with spaces untouched", "[a b.c|x]", "[a b.c|x]"},
		{"unknown hash tag untouched", "[#unknown|x|y]", "[#unknown|x|y]"},
		{"clubs without id untouched", "[club|x]", "[club|x]"},

		{"mixed", "[club1|Привет] x [#blur|бля|***] [#alias|go|https://go.dev]", "Привет x бля go https://go.dev"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ToPlain(tt.in); got != tt.want {
				t.Errorf("ToPlain(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestToRich(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"plain text is escaped", "2*2 = 4, snake_case", `2\*2 \= 4, snake\_case`},
		{"alias becomes clickable title", "жми [#alias|Подать заявку|https://example.com/form]!", `жми [Подать заявку](https://example.com/form)\!`},
		{"alias keeps vk text even when it is the url", "[#alias|vk.com/app10...|https://vk.com/app1000_-1]", `[vk\.com/app10\.\.\.](https://vk.com/app1000_-1)`},
		{"alias text escaped, url not", "[#alias|my_link|https://vk.com/a_b]", `[my\_link](https://vk.com/a_b)`},
		{"url in alias text is not an autolink", "[#alias|https://e.com|https://e.com/x]", `[https://e\.com](https://e.com/x)`},
		{"parens in url encoded", "[#alias|wiki|https://e.com/a_(b)]", "[wiki](https://e.com/a_%28b%29)"},
		{"address without scheme gets https", `[vk.com/some_page|"Some Page"]`, `["Some Page"](https://vk.com/some_page)`},
		{"mention is escaped name", "[club1|snake_case]", `snake\_case`},
		{"blur is escaped word", "[#blur|х*й|***]", `х\*й`},
		{"text around markup escaped", "a_b [club1|C] d*e", `a\_b C d\*e`},
		{"unknown markup untouched but escaped", "[1|2_3]", `\[1\|2\_3\]`},
		{"bare url is an autolink", "сайт https://e.com/a_b", "сайт <https://e.com/a_b>"},

		// line starts that markdown takes for blocks ("2." became "1.")
		{"ordered list dot", "абзац\n\n2. Пункт", "абзац\n\n2\\. Пункт"},
		{"ordered list paren", "1) раз\n2) два", "1\\) раз\n2\\) два"},
		{"indented list", "  3. x", "  3\\. x"},
		{"bullets", "- a\n+ b", "\\- a\n\\+ b"},
		{"heading and quote", "# не заголовок\n> не цитата", "\\# не заголовок\n\\> не цитата"},
		{"setext underline", "Текст\n===\n---", `Текст` + "\n" + `\=\=\=` + "\n" + `\-\-\-`},
		{"after markup", "[club1|Имя]\n1. пункт", "Имя\n1\\. пункт"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ToRich(tt.in); got != tt.want {
				t.Errorf("ToRich(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestEscape(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"letters and cyrillic untouched", "abc Привет 123", "abc Привет 123"},
		{"non-ascii punctuation untouched", "«ёлки» — да…", "«ёлки» — да…"},
		{"markup characters escaped, the rest kept", "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~",
			`\!"\#\$%\&'\(\)\*\+,\-\./:;\<\=\>?@\[\\\]^\_` + "\\`" + `{\|}\~`},
		{"telegram shows these with the backslash", `? " , : / % ; ' @ ^ { }`, `? " , : / % ; ' @ ^ { }`},
		{"gfm extras", "~~x~~ ||y|| $z$ `c`", `\~\~x\~\~ \|\|y\|\| \$z\$ ` + "\\`c\\`"},
		{"html and entity", "<b>&amp;", `\<b\>\&amp;`},
		{"newline kept", "a\nb", "a\nb"},
		{"url is escaped too", "https://e.com", `https://e\.com`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Escape(tt.in); got != tt.want {
				t.Errorf("Escape(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestEscapeKeepLinks(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"only url", "https://e.com/a_b?x=1&y=2", "<https://e.com/a_b?x=1&y=2>"},
		{"http", "http://e.com", "<http://e.com>"},
		{"url in text", "см. https://e.com тут", `см\. <https://e.com> тут`},
		{"sentence dot after url", "см. https://e.com.", `см\. <https://e.com>\.`},
		{"several marks after url", "https://e.com/x?!", `<https://e.com/x>?\!`},
		{"url in parens", "(https://e.com)", `\(<https://e.com>\)`},
		{"parens inside url kept", "https://e.com/a_(b)", "<https://e.com/a_(b)>"},
		{"two urls", "https://a.ru, https://b.ru", `<https://a.ru>, <https://b.ru>`},
		{"url at line start", "https://a.ru\nhttps://b.ru", "<https://a.ru>\n<https://b.ru>"},
		{"no scheme is plain text", "vk.com/x", `vk\.com/x`},
		{"scheme only is plain text", "https://", `https://`},
		{"scheme and a dot is plain text", "https://.", `https://\.`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EscapeKeepLinks(tt.in); got != tt.want {
				t.Errorf("EscapeKeepLinks(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
		})
	}
}
