package vkmarkup

import "testing"

func TestStripBlur(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"no markup", "просто текст", "просто текст"},
		{"single blur", "ну ты [#blur|долбоеб|&$!#%&$] конечно", "ну ты долбоеб конечно"},
		{"blur at start", "[#blur|БЛЯТЬ|&$!#%] опять", "БЛЯТЬ опять"},
		{"blur at end", "это [#blur|хуйня|&$!#%]", "это хуйня"},
		{"whole string", "[#blur|слово|замена]", "слово"},
		{"two blurs", "[#blur|раз|***] и [#blur|два|***]", "раз и два"},
		{"adjacent blurs", "[#blur|a|*][#blur|b|*]", "ab"},
		{"multiline", "строка\n[#blur|заебала|&$!#%&$]\nещё", "строка\nзаебала\nещё"},
		{"other markup untouched", "[#alias|текст|https://vk.com] и [club1|паблик]", "[#alias|текст|https://vk.com] и [club1|паблик]"},
		{"blur next to other markup", "[club1|паблик] [#blur|слово|*]", "[club1|паблик] слово"},
		{"unclosed blur left as is", "[#blur|слово|замена", "[#blur|слово|замена"},
		{"plain brackets untouched", "массив [1|2] и [#blurry]", "массив [1|2] и [#blurry]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripBlur(tt.in); got != tt.want {
				t.Errorf("StripBlur(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
		})
	}
}
