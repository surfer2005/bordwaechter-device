package main

import (
	"io"
	"net"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Prüf-Router: nimmt Modbus-TCP-Schreibaufträge an und merkt sich, was ankam.
// art: "06" = Write Single annehmen · "nur10" = 0x06 mit Ausnahme 1 ablehnen, 0x10 annehmen · "still" = ohne Antwort schließen
func pruefRouter(t *testing.T, art string) (host string, port int, auftraege *[][]byte) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var got [][]byte
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			head := make([]byte, 7)
			if _, err := io.ReadFull(c, head); err != nil {
				c.Close()
				continue
			}
			pdu := make([]byte, int(head[5])-1)
			_, _ = io.ReadFull(c, pdu)
			got = append(got, append(append([]byte{}, head...), pdu...))
			switch {
			case art == "still":
			case art == "nur10" && pdu[0] == 0x06:
				_, _ = c.Write(append(head[:4:4], 0x00, 0x03, head[6], 0x86, 0x01))
			case pdu[0] == 0x06:
				_, _ = c.Write(append(append(head[:4:4], 0x00, 0x06, head[6]), pdu...))
			case pdu[0] == 0x10:
				_, _ = c.Write(append(append(head[:4:4], 0x00, 0x06, head[6]), pdu[:5]...))
			}
			c.Close()
		}
	}()
	h, p, _ := net.SplitHostPort(ln.Addr().String())
	pi, _ := strconv.Atoi(p)
	return h, pi, &got
}

func mitPruefOrdner(t *testing.T) {
	t.Setenv("BORDWAECHTER_CONFIG", filepath.Join(t.TempDir(), "config.json"))
}

func TestRouterNeustartSchreibtRegister206(t *testing.T) {
	mitPruefOrdner(t)
	h, p, got := pruefRouter(t, "06")
	st := routerNeustartAusfuehren(41, h, p, 1)
	if !st.OK || st.Fehler != "" {
		t.Fatalf("erwartet ok, bekam %+v", st)
	}
	if len(*got) != 1 {
		t.Fatalf("erwartet 1 Auftrag, bekam %d", len(*got))
	}
	a := (*got)[0]
	// Unit 1, FC 0x06, Register 206 (0x00CE), Wert 1
	if a[6] != 1 || a[7] != 0x06 || a[8] != 0x00 || a[9] != 0xCE || a[10] != 0x00 || a[11] != 0x01 {
		t.Fatalf("falscher Auftrag % x", a)
	}
}

func TestRouterNeustartNurEinmalJeNummer(t *testing.T) {
	mitPruefOrdner(t)
	h, p, got := pruefRouter(t, "06")
	routerNeustartAusfuehren(42, h, p, 1)
	// zweiter Aufruf mit derselben Nummer (z. B. nach einem Neustart des Bordwächters, Quittung noch offen): nicht noch einmal
	st := routerNeustartAusfuehren(42, h, p, 1)
	if !st.OK || len(*got) != 1 {
		t.Fatalf("Neustart darf je Nummer nur einmal hinausgehen: %d Aufträge, %+v", len(*got), st)
	}
	routerNeustartAusfuehren(43, h, p, 1) // neue Nummer = neuer Befehl
	if len(*got) != 2 {
		t.Fatalf("neue Nummer muss neu senden: %d Aufträge", len(*got))
	}
}

func TestRouterNeustartRueckfallAuf0x10(t *testing.T) {
	mitPruefOrdner(t)
	h, p, got := pruefRouter(t, "nur10")
	st := routerNeustartAusfuehren(44, h, p, 1)
	if !st.OK {
		t.Fatalf("mit 0x10 muss es klappen: %+v", st)
	}
	if len(*got) != 2 || (*got)[1][7] != 0x10 {
		t.Fatalf("erwartet 0x06 abgelehnt, dann 0x10: %d Aufträge", len(*got))
	}
}

func TestRouterNeustartOhneAntwortGiltAlsGesendet(t *testing.T) {
	mitPruefOrdner(t)
	h, p, _ := pruefRouter(t, "still")
	st := routerNeustartAusfuehren(45, h, p, 1)
	if !st.OK {
		t.Fatalf("ohne Antwort startet der Router vermutlich schon neu — kein Fehler: %+v", st)
	}
}

func TestRouterNeustartFehlerOhneAdresseOderAbgelehnt(t *testing.T) {
	mitPruefOrdner(t)
	if st := routerNeustartAusfuehren(46, "", 502, 1); st.OK || st.Fehler == "" {
		t.Fatalf("ohne Router-Adresse muss es ein Fehler sein: %+v", st)
	}
	// Verbindung abgelehnt (kein Router am Anschluss)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	h, p, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	pi, _ := strconv.Atoi(p)
	routerSchreibenAlt := routerSchreiben
	defer func() { routerSchreiben = routerSchreibenAlt }()
	start := time.Now()
	if st := routerNeustartAusfuehren(47, h, pi, 1); st.OK || st.Fehler == "" {
		t.Fatalf("abgelehnte Verbindung muss ein Fehler sein: %+v", st)
	}
	if time.Since(start) > 6*time.Second {
		t.Fatal("zu langsam")
	}
}
