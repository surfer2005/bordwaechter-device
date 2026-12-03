package main

import (
	"fmt"
	"io"
	"net"
	"time"
)

// modbusAusnahme: der Teilnehmer HAT geantwortet, aber mit einer Modbus-Ausnahme (z. B. unbekanntes Register).
// Davon zu unterscheiden ist „keine Antwort“ (Zeitüberschreitung, Verbindung abgelehnt/abgebrochen) — s. smKeineAntwort.
type modbusAusnahme struct {
	fc   byte
	code byte // Ausnahme-Code (1 = Funktion unbekannt, 2 = Register unbekannt …); 0 = nicht gelesen
}

func (e modbusAusnahme) Error() string {
	if e.code != 0 {
		return fmt.Sprintf("modbus-fehler/ausnahme (fc=0x%02x, code=%d)", e.fc, e.code)
	}
	return fmt.Sprintf("modbus-fehler/ausnahme (fc=0x%02x)", e.fc)
}

// Minimaler Modbus-TCP-Client (nur Function Code 0x03 = Read Holding Registers), stdlib-only.
// Reicht, um die GPS-Register eines Teltonika-Routers zu lesen.
func modbusReadHolding(host string, port, unit, startReg, count int, timeout time.Duration) ([]uint16, error) {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", host, port), timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	// MBAP (7 Byte): TransID(2), Proto(2)=0, Länge(2)=6, Unit(1) + PDU: FC(1), Start(2), Anzahl(2)
	req := []byte{
		0x00, 0x01, 0x00, 0x00, 0x00, 0x06, byte(unit),
		0x03, byte(startReg >> 8), byte(startReg), byte(count >> 8), byte(count),
	}
	if _, err := conn.Write(req); err != nil {
		return nil, err
	}
	head := make([]byte, 9) // MBAP(7)+FC(1)+ByteCount(1)
	if _, err := io.ReadFull(conn, head); err != nil {
		return nil, err
	}
	if head[7] != 0x03 {
		return nil, modbusAusnahme{fc: head[7]}
	}
	bc := int(head[8])
	data := make([]byte, bc)
	if _, err := io.ReadFull(conn, data); err != nil {
		return nil, err
	}
	regs := make([]uint16, bc/2)
	for i := range regs {
		regs[i] = uint16(data[2*i])<<8 | uint16(data[2*i+1])
	}
	return regs, nil
}

// modbusWriteRegister schreibt EIN Register: Function Code 0x06 (Write Single Register). Antwortet der Teilnehmer mit
// „Funktion unbekannt“ (Ausnahme-Code 1), dasselbe noch einmal mit 0x10 (Write Multiple Registers, ein Register).
// Gebraucht für den Router-Neustart per Modbus (routerneustart.go).
func modbusWriteRegister(host string, port, unit, reg int, value uint16, timeout time.Duration) error {
	err := modbusSchreiben(host, port, unit, reg, value, 0x06, timeout)
	if ae, ok := err.(modbusAusnahme); ok && ae.code == 1 {
		return modbusSchreiben(host, port, unit, reg, value, 0x10, timeout)
	}
	return err
}

func modbusSchreiben(host string, port, unit, reg int, value uint16, fc byte, timeout time.Duration) error {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", host, port), timeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	var pdu []byte
	if fc == 0x06 {
		pdu = []byte{0x06, byte(reg >> 8), byte(reg), byte(value >> 8), byte(value)}
	} else {
		pdu = []byte{0x10, byte(reg >> 8), byte(reg), 0x00, 0x01, 0x02, byte(value >> 8), byte(value)}
	}
	req := append([]byte{0x00, 0x02, 0x00, 0x00, 0x00, byte(len(pdu) + 1), byte(unit)}, pdu...)
	if _, err := conn.Write(req); err != nil {
		return err
	}
	head := make([]byte, 8) // MBAP(7) + FC(1)
	if _, err := io.ReadFull(conn, head); err != nil {
		return keineBestaetigung{err}
	}
	if head[7] == fc|0x80 {
		c := make([]byte, 1)
		_, _ = io.ReadFull(conn, c)
		return modbusAusnahme{fc: head[7], code: c[0]}
	}
	if head[7] != fc {
		return modbusAusnahme{fc: head[7]}
	}
	rest := make([]byte, 4) // beide Antworten: Register(2) + Wert bzw. Anzahl(2)
	if _, err := io.ReadFull(conn, rest); err != nil {
		return keineBestaetigung{err}
	}
	return nil
}

// keineBestaetigung: der Schreibauftrag ist hinausgegangen, eine Antwort kam aber nicht (mehr) — beim Neustart des
// Routers kann er schon neu starten, bevor er antwortet. Von einer Ablehnung (modbusAusnahme, Verbindung abgelehnt) zu
// unterscheiden.
type keineBestaetigung struct{ err error }

func (e keineBestaetigung) Error() string { return "keine Bestätigung: " + e.err.Error() }
