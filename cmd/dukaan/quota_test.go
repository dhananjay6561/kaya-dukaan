package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
)

func TestAVoiceNotePastTheShopsAudioQuotaIsNotHeard(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 880)
	f := &fakeGroq{heard: "Suresh ne 300 udhaar liya"}
	h.withGroq(f)
	h.st.AudioQuota = store.AudioQuota{Day: 1, Keep: time.Hour}
	ctx := context.Background()

	out, err := handleWhatsApp(ctx, h.srv, h.ag, h.st, "", wa.Incoming{Phone: ownerA, Audio: []byte("OggS fake"), AudioMime: "audio/ogg"})
	if err != nil || out == nil || !strings.Contains(out.Text, "सीमा पूरी हो गई") {
		t.Fatalf("the owner's voice note past the quota: %+v (%v), want the used-up line", out, err)
	}
	out, err = handleWhatsApp(ctx, h.srv, h.ag, h.st, "", wa.Incoming{Phone: ramesh, Audio: []byte("OggS fake"), AudioMime: "audio/ogg"})
	if err != nil || out == nil {
		t.Fatalf("a customer's voice note past the quota: %+v (%v)", out, err)
	}
	var heard, audio int
	if err := h.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE text LIKE '%Suresh ne 300%'), (SELECT count(*) FROM audio) FROM messages WHERE shop_id = $1`, shop).Scan(&heard, &audio); err != nil {
		t.Fatal(err)
	}
	if f.stt != 0 || heard != 0 || audio != 0 {
		t.Fatalf("past the quota: %d speech to text calls, %d heard notes kept, %d recordings; want none", f.stt, heard, audio)
	}
}

func TestAWhatsAppVoiceNoteOfAnyTypeIsStillHeard(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 880)
	h.withGroq(&fakeGroq{heard: "Suresh ne 300 udhaar liya"})
	ctx := context.Background()
	for _, c := range []struct{ phone, mime string }{
		{ownerA, ""}, {ownerA, "audio/amr"}, {ownerA, "text/html"}, {ramesh, "audio/3gpp"},
	} {
		out, err := handleWhatsApp(ctx, h.srv, h.ag, h.st, "", wa.Incoming{Phone: c.phone, Audio: []byte("OggS fake"), AudioMime: c.mime})
		if err != nil || out == nil {
			t.Fatalf("a %q voice note from %s: %+v (%v), want it heard", c.mime, c.phone, out, err)
		}
	}
	var heard, html int
	if err := h.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE text LIKE '%Suresh ne 300%'), (SELECT count(*) FROM audio WHERE mime NOT LIKE 'audio/%') FROM messages WHERE shop_id = $1`, shop).Scan(&heard, &html); err != nil {
		t.Fatal(err)
	}
	if heard != 4 || html != 0 {
		t.Fatalf("heard %d voice notes and kept %d that are not audio, want 4 and none", heard, html)
	}
}
