package imgmask

import (
	"testing"

	"github.com/yetone/magpie/internal/redact"
)

// #11298: an OCR word that is just the dollar sign must be covered too.
func TestDollarPasswordImage(t *testing.T) {
	for _, separate := range []bool{false, true} {
		line := words(20, "Password:", "$k9#mPq2v1")
		if separate {
			line = words(20, "Password:", "$", "k9#mPq2v1")
			line[2].Space = false
		}
		undo := SetEngine(&fake{lines: []Line{line}})
		in := blank(t, "png", 400, 80)
		out := Mask("image/png", in, redact.Options{Secrets: true})
		undo()
		if out.Unread != nil || len(out.Hits) != 1 {
			t.Fatalf("separate=%v: want one masked password, got %d hits, unread=%v", separate, len(out.Hits), out.Unread)
		}
		if !paintedOver(decoded64(t, out.Data), line[1].Box) {
			t.Errorf("separate=%v: the dollar sign was not painted over", separate)
		}
	}
}

func TestDollarReferenceImageStays(t *testing.T) {
	undo := SetEngine(&fake{lines: []Line{words(20, "Password:", "$DB_PASS")}})
	defer undo()
	in := blank(t, "png", 400, 80)
	out := Mask("image/png", in, redact.Options{Secrets: true})
	if out.Unread != nil || len(out.Hits) != 0 || out.Data != in {
		t.Fatal("a variable reference must leave the image unchanged")
	}
}
