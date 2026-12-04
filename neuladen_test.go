package main

// Neu laden nach einem Update (neuladen.js, ab 0.1.163). Die Regel selbst prüft server/test/bordgeraet-neuladen.test.js
// (gleiche Datei, läuft in verify.sh); hier nur, dass der Dienst sie mit seiner Fassung ausliefert und beide Kiosk-Seiten
// sie einbinden.

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNeuladenJSMitFassung(t *testing.T) {
	rec := httptest.NewRecorder()
	handleNeuladenJS(rec, httptest.NewRequest("GET", "/neuladen.js", nil))
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/javascript") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	stand, _ := json.Marshal(version)
	body := rec.Body.Bytes()
	kopf := "var KAI_SEITE_STAND = " + string(stand) + ";\n"
	if !bytes.HasPrefix(body, []byte(kopf)) {
		t.Fatalf("Kopf fehlt: %q", string(body[:minInt(len(body), 80)]))
	}
	if !bytes.Equal(body[len(kopf):], neuladenJS) {
		t.Fatal("neuladen.js nicht vollständig ausgeliefert")
	}
}

func TestKioskSeitenLadenNeu(t *testing.T) {
	for name, seite := range map[string][]byte{"seekarte.html": seekarteHTML, "display.html": displayHTML} {
		if !bytes.Contains(seite, []byte(`<script src="/neuladen.js"></script>`)) {
			t.Errorf("%s bindet neuladen.js nicht ein", name)
		}
	}
}
