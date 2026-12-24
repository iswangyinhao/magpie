package imgmask

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/yetone/magpie/internal/redact"
)

// Windows OCR, en-US followed by zh-Hans-CN, reads the same password
// twice: differently at 14px, alike at 16px, and in two words in English
// but one in Chinese on the italic JPEG. These are its real reads of
// card and edgeCard on Windows, not boxes made up for the test (#11306).
func windowsReads(t testing.TB) map[string][]Line {
	t.Helper()
	b, err := os.ReadFile("testdata/windows-ocr-reads.json")
	if err != nil {
		t.Fatal(err)
	}
	var reads map[string][]Line
	if err := json.Unmarshal(b, &reads); err != nil {
		t.Fatal(err)
	}
	return reads
}

// All languages' detections still cover the image, but the same physical
// value gets one label: its widest read's, the first on a tie. Otherwise
// two different placeholders are drawn on top of each other at 14px.
func TestMaskLanguageReadsHaveOneLabel(t *testing.T) {
	f := &fake{}
	t.Cleanup(SetEngine(f))
	reads := windowsReads(t)
	for _, size := range []float64{14, 16, 0} {
		name := fmt.Sprintf("%vpx", size)
		typ := "image/png"
		var data string
		if size == 0 {
			name = "light, jpeg"
			typ = "image/jpeg"
			_, _, data = edgeCards[1].drawn(t)
		} else {
			data, _ = card(t, size, sshCard...)
		}
		t.Run(name, func(t *testing.T) {
			f.lines = reads[name]
			if len(f.lines) == 0 {
				t.Fatal("missing native read")
			}
			purge()
			text, pos := textOf(f.lines)
			var ps []patch
			for _, p := range redact.Drawn(text, both) {
				ps = append(ps, patchesOf(f.lines, pos, text, p)...)
			}
			if len(ps) != 2 {
				t.Fatalf("want two language detections, got %d in %s", len(ps), text)
			}
			want := ps[0]
			if ps[1].box.Dx() > want.box.Dx() {
				want = ps[1]
			}
			for _, p := range ps {
				if !p.box.In(want.box) {
					t.Fatalf("detections aren't of the same region: %v, %v", want.box, p.box)
				}
			}
			want.lo, want.hi = room(f.lines, want.box)
			img, err := decode(data)
			if err != nil {
				t.Fatal(err)
			}
			_, out, err := cover(img, []patch{want})
			if err != nil {
				t.Fatal(err)
			}
			r := Mask(typ, data, both)
			if r.Unread != nil {
				t.Fatal(r.Unread)
			}
			if r.Data != base64.StdEncoding.EncodeToString(out) {
				t.Error("the password is painted with overlapping language labels, want one readable placeholder")
			}
			if size == 0 {
				c := edgeCards[1]
				m, bare, _ := c.drawn(t)
				if n := leaves(m, bare, painted(img.img, want)); n != 0 {
					t.Errorf("the final region leaves %d pixels of the password", n)
				}
			}
		})
	}
}

// Two physical copies of one password and neighbouring, different emails
// keep their own boxes and labels when another language reads them too.
func TestMaskLanguageReadsKeepSeparateValues(t *testing.T) {
	data, lines := card(t, 14, sshCard[3], sshCard[3], "Email: a@foo.dev b@bar.dev")
	f := &fake{lines: lines}
	t.Cleanup(SetEngine(f))
	purge()
	want := Mask("image/png", data, both)
	if len(want.Hits) != 4 {
		t.Fatalf("want two password locations and two emails, got %+v", want.Hits)
	}
	f.lines = append(append([]Line(nil), lines...), lines...)
	purge()
	got := Mask("image/png", data, both)
	if got.Unread != nil {
		t.Fatal(got.Unread)
	}
	if got.Data != want.Data {
		t.Error("reading the values twice changes their separate masks or labels")
	}
}
