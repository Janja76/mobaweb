package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// The publisher's commands, on his own computer (0.26.0):
//   moba kljuc-izdanja novi [fajl]        a new release key, locked with a password
//   moba kljuc-izdanja javni [fajl]       the public half (it goes into Moba)
//   moba potpisi-izdanje <zip> [fajl]     sign the programs in mobaweb-server.zip

const defaultReleaseKeyFile = "moba-izdanje.kljuc"

var stdinLines = bufio.NewReader(os.Stdin)

func askPassword(prompt string) string {
	fmt.Print(prompt)
	restore := echoOff()
	line, _ := stdinLines.ReadString('\n')
	restore()
	fmt.Println()
	return strings.TrimRight(line, "\r\n")
}

func runReleaseKey(args []string) error {
	what, file := "", defaultReleaseKeyFile
	if len(args) > 0 {
		what = args[0]
	}
	if len(args) > 1 {
		file = args[1]
	}
	switch what {
	case "novi":
		if _, err := os.Stat(file); err == nil {
			return fmt.Errorf("fajl %s već postoji; ne prepisujem ga (ključ bi se izgubio)", file)
		}
		p1 := askPassword("Lozinka za ključ (bar 12 znakova, ne prikazuje se): ")
		p2 := askPassword("Ponovi lozinku: ")
		if p1 != p2 {
			return errors.New("lozinke se ne slažu")
		}
		b, pub, err := newReleaseKey(p1)
		if err != nil {
			return err
		}
		if err := os.WriteFile(file, b, 0o600); err != nil {
			return err
		}
		fmt.Printf("\nKljuč izdanja je u fajlu %s, zaključan tvojom lozinkom.\n", file)
		fmt.Println("Čuvaj fajl i lozinku kao ostale tajne (menadžer lozinki, USB). Bez njih se izdanja ne mogu potpisati.")
		fmt.Println("\nJavni deo (nije tajna; pošalji ga da se ugradi u Mobu):")
		fmt.Println("  " + pub)
		return nil
	case "javni":
		b, err := os.ReadFile(file) // #nosec G304 -- fajl koji je vlasnik naveo
		if err != nil {
			return err
		}
		pub, err := releaseKeyPub(b)
		if err != nil {
			return err
		}
		fmt.Println(pub)
		return nil
	}
	return errors.New("upotreba: moba kljuc-izdanja novi|javni [fajl]")
}

func runSignRelease(args []string) error {
	if len(args) < 1 {
		return errors.New("upotreba: moba potpisi-izdanje mobaweb-server.zip [fajl-sa-kljucem]")
	}
	file := defaultReleaseKeyFile
	if len(args) > 1 {
		file = args[1]
	}
	b, err := os.ReadFile(file) // #nosec G304 -- fajl koji je vlasnik naveo
	if err != nil {
		return fmt.Errorf("ključ izdanja (%s): %v", file, err)
	}
	priv, err := openReleaseKey(b, askPassword("Lozinka ključa izdanja: "))
	if err != nil {
		return err
	}
	info, err := signReleaseZip(args[0], priv)
	if err != nil {
		return err
	}
	fmt.Printf("Potpisano: Moba %s, programi za %d sistema. Paket sada šalji na server kao i do sada.\n", info.Version, len(info.Files))
	return nil
}
