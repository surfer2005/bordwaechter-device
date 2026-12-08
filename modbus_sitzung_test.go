package main

import (
	"io"
	"net"
	"testing"
	"time"
)

// Prüf-Teilnehmer wie der Marstek: nimmt genau EINE Verbindung an (danach ist der Port zu) und beantwortet darauf
// beliebig viele Anfragen. Register r liefert den Wert r+1; Schreiben wird bestätigt und gemerkt.
func einVerbindungsServer(t *testing.T) (string, int, map[int]uint16) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	geschrieben := map[int]uint16{}
	go func() {
		c, err := ln.Accept()
		ln.Close() // weitere Verbindungen werden abgelehnt
		if err != nil {
			return
		}
		defer c.Close()
		for {
			head := make([]byte, 7)
			if _, err := io.ReadFull(c, head); err != nil {
				return
			}
			n := int(head[4])<<8 | int(head[5])
			pdu := make([]byte, n-1)
			if _, err := io.ReadFull(c, pdu); err != nil {
				return
			}
			reg := int(pdu[1])<<8 | int(pdu[2])
			var antw []byte
			switch pdu[0] {
			case 0x03:
				cnt := int(pdu[3])<<8 | int(pdu[4])
				antw = []byte{0x03, byte(2 * cnt)}
				for i := 0; i < cnt; i++ {
					v := uint16(reg + i + 1)
					if w, ok := geschrieben[reg+i]; ok {
						v = w
					}
					antw = append(antw, byte(v>>8), byte(v))
				}
			case 0x06:
				geschrieben[reg] = uint16(pdu[3])<<8 | uint16(pdu[4])
				antw = pdu
			}
			out := append([]byte{head[0], head[1], 0, 0, byte((len(antw) + 1) >> 8), byte(len(antw) + 1), head[6]}, antw...)
			c.Write(out)
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", addr.Port, geschrieben
}

func TestSitzungEineVerbindungVieleRegister(t *testing.T) {
	host, port, _ := einVerbindungsServer(t)
	for _, reg := range []int{32104, 30001, 32202, 35000, 42000} {
		v, err := sitzungLesen(host, port, 1, reg, 1, 2*time.Second)
		if err != nil {
			t.Fatalf("Register %d: %v (zweite Verbindung wäre abgelehnt worden)", reg, err)
		}
		if int(v[0]) != reg+1 {
			t.Fatalf("Register %d: %d", reg, v[0])
		}
	}
	if err := sitzungSchreiben(host, port, 1, 42000, 21930, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	v, err := sitzungLesen(host, port, 1, 42000, 1, 2*time.Second)
	if err != nil || v[0] != 21930 {
		t.Fatalf("geschrieben/gelesen: %v %v", v, err)
	}
	// Alte Einzelverbindungs-Lesart scheitert am selben Teilnehmer (Gegenprobe, deshalb die Sitzung)
	if _, err := modbusReadHolding(host, port, 1, 30001, 1, time.Second); err == nil {
		t.Fatal("zweite Verbindung hätte abgelehnt werden müssen")
	}
}
