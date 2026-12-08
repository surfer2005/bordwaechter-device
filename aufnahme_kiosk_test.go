package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Aufnahme-Knopf der KAI-Seekarte am Schiffsterminal (ab 0.1.168): nur über den KAI-Kiosk im Schiffsnetz mit dem Lese-Schlüssel
// (bord_token), nur am Bordwächter, nur mit eingeschaltetem Knopf; dieselben Aktionen wie der Knopf auf der Seekarte am Monitor.
func bordAufnahme(a *App, method, query string) (int, map[string]any) {
	rec := httptest.NewRecorder()
	a.handleBordAufnahme(rec, httptest.NewRequest(method, "/api/bord/aufnahme?"+query, nil))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestBordAufnahmeSchluesselKnopfAktionen(t *testing.T) {
	mitPruefOrdner(t)
	bordTok, bordTokGeladen = "", false
	a := &App{cfg: defaultConfig()}
	aufn.mu.Lock()
	aufn.bereit, aufn.hinweis, aufn.lauf, aufn.fertig = true, "", nil, nil
	aufn.mu.Unlock()

	// ohne Schlüssel aus KAI: gesperrt
	if c, _ := bordAufnahme(a, "GET", "token=x"); c != 403 {
		t.Fatalf("ohne Schlüssel: %d", c)
	}
	setBordToken("bt-123")
	if c, _ := bordAufnahme(a, "POST", "token=falsch&aktion=start"); c != 403 {
		t.Fatalf("falscher Schlüssel: %d", c)
	}
	// Stand lesen geht, Knopf aus → Start 403 mit Hinweis
	c, out := bordAufnahme(a, "GET", "token=bt-123")
	if c != 200 || out["aufnahme"].(map[string]any)["knopf"] != false {
		t.Fatalf("Stand: %d %v", c, out)
	}
	c, out = bordAufnahme(a, "POST", "token=bt-123&aktion=start")
	if c != 403 || !strings.Contains(out["hinweis"].(string), "nicht eingeschaltet") {
		t.Fatalf("Knopf aus: %d %v", c, out)
	}
	// Knopf an: unbekannte Aktion 400, Start, +2 Min., Stopp
	a.cfg.Aufnahme.SeekarteKnopf = true
	if c, _ := bordAufnahme(a, "POST", "token=bt-123&aktion=loeschen"); c != 400 {
		t.Fatalf("unbekannte Aktion: %d", c)
	}
	c, out = bordAufnahme(a, "POST", "token=bt-123&aktion=start")
	z := out["aufnahme"].(map[string]any)
	if c != 200 || out["ok"] != true || z["laeuft"] != true {
		t.Fatalf("Start: %d %v", c, out)
	}
	aufn.mu.Lock()
	ausl := aufn.lauf.Ausloeser
	aufn.mu.Unlock()
	if ausl != "kiosk" || ausloeserText(ausl) != "Knopf am Schiffsterminal" {
		t.Fatalf("Auslöser: %q", ausl)
	}
	// dieselbe EINE Aufnahme: Start vom Monitor startet keine zweite
	if ok, _ := a.aufnahmeDruck("start"); ok {
		t.Fatal("zweite Aufnahme gestartet")
	}
	c, out = bordAufnahme(a, "POST", "token=bt-123&aktion=plus")
	if c != 200 || out["ok"] != true || out["aufnahme"].(map[string]any)["verlaengert"] == nil {
		t.Fatalf("+2 Min.: %d %v", c, out)
	}
	c, out = bordAufnahme(a, "POST", "token=bt-123&aktion=verwerfen")
	if c != 200 || out["ok"] != true {
		t.Fatalf("Verwerfen: %d %v", c, out)
	}
	bis := time.Now().Add(5 * time.Second)
	for time.Now().Before(bis) {
		aufn.mu.Lock()
		weg := aufn.lauf == nil
		aufn.mu.Unlock()
		if weg {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if n := warteAnzahl(); n != 0 {
		t.Fatalf("verworfen, aber %d in der Warteschlange", n)
	}
	c, out = bordAufnahme(a, "POST", "token=bt-123&aktion=stopp")
	if c != 200 || out["ok"] != false || !strings.Contains(out["hinweis"].(string), "schon beendet") {
		t.Fatalf("Stopp ohne Aufnahme: %d %v", c, out)
	}
	// an einem Bildschirm (Rolle aus KAI) gibt es keine Aufnahme
	a.cfg.Rolle = "bildschirm"
	if c, _ := bordAufnahme(a, "GET", "token=bt-123"); c != 404 {
		t.Fatalf("Bildschirm: %d", c)
	}
}
