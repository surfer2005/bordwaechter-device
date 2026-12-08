package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func f64(v float64) *float64 { return &v }

// Ohne Netz: Schnappschüsse mit Messzeit puffern (auch auf der Platte); ist KAI wieder da, kommen sie älteste zuerst
// mit ihrer Zeit an. Ein altes KAI (ohne „nachgeliefert“) kann nichts nachtragen → Puffer verworfen.
func TestRouterPufferLiefertNach(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BORDWAECHTER_CONFIG", filepath.Join(dir, "config.json"))
	rPuffer = &routerPuffer{}
	erreichbar, altesKai := false, false
	var live []string
	var nach []routerSchnapp
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !erreichbar {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		var body struct {
			At              string          `json:"at"`
			Schnappschuesse []routerSchnapp `json:"schnappschuesse"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Schnappschuesse != nil {
			nach = append(nach, body.Schnappschuesse...)
			if altesKai {
				_, _ = w.Write([]byte(`{"ok":true,"gespeichert":0}`))
				return
			}
			_, _ = w.Write([]byte(`{"ok":true,"nachgeliefert":1}`))
			return
		}
		live = append(live, body.At)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	k := newKaiClient(srv.URL, "tok")
	rr := func(lat float64) []routerReading { return []routerReading{{Measure: "gps_latitude", Num: f64(lat)}} }
	t0 := time.Date(2026, 12, 8, 18, 26, 0, 0, time.UTC)

	for i := 0; i < 3; i++ { // drei Minuten ohne Netz
		routerMelden(k, rr(47.64-float64(i)*0.01), t0.Add(time.Duration(i)*time.Minute))
	}
	if rPuffer.anzahl() != 3 {
		t.Fatalf("ohne Netz 3 im Puffer erwartet, %d", rPuffer.anzahl())
	}
	if _, err := os.Stat(filepath.Join(rpOrdner(), "puffer.json")); err != nil {
		t.Fatal("Puffer muss auf der Platte liegen")
	}
	rPuffer = &routerPuffer{}
	rPuffer.laden() // „Neustart“
	if rPuffer.anzahl() != 3 {
		t.Fatalf("nach Neustart 3 erwartet, %d", rPuffer.anzahl())
	}
	erreichbar = true
	routerMelden(k, rr(47.60), t0.Add(3*time.Minute))
	if rPuffer.anzahl() != 0 || len(nach) != 4 {
		t.Fatalf("alles nachgeliefert erwartet: Puffer %d, angekommen %d", rPuffer.anzahl(), len(nach))
	}
	if nach[0].At != "2026-12-08T18:26:00.000Z" || nach[3].At != "2026-12-08T18:29:00.000Z" {
		t.Fatalf("Reihenfolge/Messzeit: %s … %s", nach[0].At, nach[3].At)
	}
	routerMelden(k, rr(47.59), t0.Add(4*time.Minute)) // wieder normal: live mit Messzeit
	if len(live) != 1 || live[0] != "2026-12-08T18:30:00.000Z" {
		t.Fatalf("live: %v", live)
	}
	// altes KAI: Puffer wird verworfen statt ewig zu wachsen
	erreichbar = false
	routerMelden(k, rr(47.5), t0.Add(5*time.Minute))
	erreichbar, altesKai = true, true
	routerMelden(k, rr(47.5), t0.Add(6*time.Minute))
	if rPuffer.anzahl() != 0 {
		t.Fatalf("altes KAI: Puffer muss leer sein, %d", rPuffer.anzahl())
	}
}

func TestRouterPufferObergrenze(t *testing.T) {
	var l []routerSchnapp
	for i := 0; i < 10; i++ {
		l = rpAufnehmen(l, routerSchnapp{At: string(rune('a' + i))}, 4)
	}
	if len(l) != 4 || l[0].At != "g" {
		t.Fatalf("älteste fallen raus: %v", l)
	}
}

func TestRouterKonfigUebersteht(t *testing.T) {
	t.Setenv("BORDWAECHTER_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	rpKonfigSichern(teltonikaCfg{Host: "192.168.1.1", Port: 502, Regs: []tRegDef{{addr: 143, count: 2, typ: "float32", measure: "gps_latitude"}}})
	kc, ok := rpKonfigLaden()
	if !ok || kc.Host != "192.168.1.1" || len(kc.Regs) != 1 || kc.Regs[0].addr != 143 || kc.Regs[0].measure != "gps_latitude" {
		t.Fatalf("Konfig nicht übernommen: %+v", kc)
	}
}
