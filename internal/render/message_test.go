package render

import "testing"

func TestKindString(t *testing.T) {
	if got := KindAlbum.String(); got != "album" {
		t.Errorf("KindAlbum.String() = %q, want album", got)
	}
	if got := Kind(99).String(); got != "Kind(99)" {
		t.Errorf("Kind(99).String() = %q, want Kind(99)", got)
	}
}
