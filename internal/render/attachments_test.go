package render

import (
	"reflect"
	"strings"
	"testing"

	"github.com/cblpok-git/content_manager/internal/content"
)

func TestSplitAttachmentsLinks(t *testing.T) {
	link := func(title, url string) content.Attachment {
		return content.Attachment{Type: "link", Title: title, URL: url}
	}
	tests := []struct {
		name string
		link content.Attachment
		text string // post text after vkmarkup.ToPlain
		want []string
	}{
		// a link attachment is a card in VK: title + address. It is shown even
		// when the text has the address: the card is what the author attached
		{"title and url", link("Новость", "https://e.com/news"), "текст", []string{"Новость https://e.com/news"}},
		{"empty text", link("Новость", "https://e.com/news"), "", []string{"Новость https://e.com/news"}},
		{"url already in text: card still shown", link("Заголовок", "https://t.me/example/1"), "читай https://t.me/example/1", []string{"Заголовок https://t.me/example/1"}},
		{"no title: no card", link("", "https://e.com"), "текст", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, lines, _, err := splitAttachments([]content.Attachment{tt.link}, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(lines, tt.want) {
				t.Errorf("lines = %q, want %q", lines, tt.want)
			}
		})
	}
}

func TestDisplayName(t *testing.T) {
	doc := func(title, file string) content.Attachment {
		return content.Attachment{Type: "doc", Title: title, File: file}
	}
	tests := []struct {
		name string
		a    content.Attachment
		want string
	}{
		{"title with the same extension", doc("Some_document.pdf", "doc_0.pdf"), "Some_document.pdf"},
		{"cyrillic, spaces and plus kept", doc("Вопросы + Ответы.pdf", "doc_0.pdf"), "Вопросы + Ответы.pdf"},
		{"title without extension", doc("Отчёт", "doc_1.docx"), "Отчёт.docx"},
		{"extension case ignored", doc("Отчёт.PDF", "doc_0.pdf"), "Отчёт.PDF"},
		{"other extension: the file decides", doc("a.txt", "doc_0.pdf"), "a.txt.pdf"},
		{"no title: export name", doc("", "doc_0.pdf"), "doc_0.pdf"},
		{"spaces-only title: export name", doc("   ", "doc_0.pdf"), "doc_0.pdf"},
		{"bad characters replaced", doc(`2023/24: план "А"?.pdf`, "doc_0.pdf"), "2023_24_ план _А__.pdf"},
		{"control characters replaced", doc("a\tb\nc.pdf", "doc_0.pdf"), "a_b_c.pdf"},
		{"edges trimmed", doc("  план.pdf  ", "doc_0.pdf"), "план.pdf"},
		{"bin: vk gave no extension, keep title as is", doc("notes.djvu", "doc_0.bin"), "notes.djvu"},
		{"bin and no extension in title", doc("notes", "doc_0.bin"), "notes"},
		{"long title cut, extension kept", doc(strings.Repeat("я", 300)+".pdf", "doc_0.pdf"), strings.Repeat("я", 96) + ".pdf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := displayName(tt.a); got != tt.want {
				t.Errorf("displayName(%q, %q) = %q, want %q", tt.a.Title, tt.a.File, got, tt.want)
			}
		})
	}
}

func TestPlanPostDocumentNames(t *testing.T) {
	pdf := content.Attachment{Type: "doc", File: "doc_0.pdf", Title: "Заявление.pdf"}
	gif := content.Attachment{Type: "doc", File: "doc_1.mp4", Title: "котик.gif", Animation: true}
	photo := content.Attachment{Type: "photo", File: "photo_0.jpg"}
	post := func(atts ...content.Attachment) content.Post {
		return content.Post{ID: 100, Dir: "posts/000100", Attachments: atts}
	}

	tests := []struct {
		name      string
		post      content.Post
		wantNames []string
	}{
		{"single document", post(pdf), []string{"Заявление.pdf"}},
		{"document in rich", post(photo, pdf), []string{"", "Заявление.pdf"}},
		{"animation has no name: it is not a document", post(gif), []string{""}},
		{"animation in rich", post(photo, gif), []string{"", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, err := testRenderer(testRoot).PlanPost(tt.post, "", nil)
			if err != nil {
				t.Fatalf("Plan: %v", err)
			}
			var names []string
			for _, f := range msg.Files {
				names = append(names, f.Name)
			}
			if !reflect.DeepEqual(names, tt.wantNames) {
				t.Errorf("names = %q, want %q", names, tt.wantNames)
			}
		})
	}
}
