package main

import (
	"html"
	"strings"
)

// The builder's English page (0.33.0): the owner writes the _en version of a
// field; the fixed words of the page (buttons, labels, days, the parts'
// default headings and the example forms' labels) come from here. A text with
// no English version stays as the owner wrote it.
var gEN = map[string]string{
	// the page
	"Preskoči na sadržaj": "Skip to the content", "Meni": "Menu", "Pozovi": "Call", "Brze veze": "Quick links", "Mapa": "Map",
	"Adresa": "Address", "Telefon": "Phone", "Mejl": "E-mail", "Mreže": "Social", "Radno vreme": "Opening hours",
	"zatvoreno": "closed", "non-stop": "open 24 hours", "Sve": "All", "Dodaj u upit": "Add to the enquiry",
	"Uputstva do nas": "Directions", "Otvori u Google mapama": "Open in Google Maps",
	"Sajt radi iz Mobe": "This site runs on Moba", "slobodno": "free", "zauzeto": "booked",
	"Ponedeljak": "Monday", "Utorak": "Tuesday", "Sreda": "Wednesday", "Četvrtak": "Thursday", "Petak": "Friday", "Subota": "Saturday", "Nedelja": "Sunday",
	// placeholders in the preview
	"Ovde ide tvoja fotografija": "Your photo goes here", "Fotografija (nije obavezna)": "Photo (optional)", "Fotografija": "Photo",
	"Mapa se pojavi kad upišeš adresu i potvrdiš mesto":           "The map appears once you enter the address and confirm the place",
	"Izaberi formu za ovaj deo (Poruke i mejl → Uređivač formi).": "Choose a form for this part (Messages and e-mail → Form editor).",
	// default headings and menu names
	"O nama": "About us", "Cene": "Prices", "Usluge i cene": "Services and prices", "Galerija": "Gallery", "Termini": "Booking",
	"Datumi": "Dates", "Kontakt": "Contact", "Zakaži termin": "Book an appointment", "Slobodni datumi": "Free dates",
	"Pošalji upit": "Send an enquiry", "Tim": "Team", "Naš tim": "Our team", "Utisci": "Reviews", "Šta kažu naši gosti": "What our guests say",
	"Pitanja": "FAQ", "Radovi": "Work", "Pročitaj": "Read more", "Svi tekstovi": "All posts", "Početna": "Home", "Drugi tekstovi": "Other posts", "Kategorije": "Categories", "Pogledaj ceo projekat": "See the whole project", "Recenzije": "Reviews", "Česta pitanja": "Frequently asked questions",
	// the main buttons of the kinds
	"Rezerviši sto": "Book a table", "Poruči": "Order", "Zatraži ponudu": "Ask for a quote", "Prijavi se": "Sign up",
	"Rezerviši datum": "Book a date", "Rezerviši termin": "Book a slot", "Proveri datume": "Check the dates",
	// the example forms
	"Ime": "Name", "Ime i prezime": "Full name", "Poruka": "Message", "Datum": "Date", "Vreme": "Time", "Broj gostiju": "Number of guests",
	"Napomena": "Note", "Šta poručuješ": "What would you like to order", "Za kada": "For when", "Adresa za dostavu (ako treba)": "Delivery address (if needed)",
	"Mesto / adresa": "Place / address", "Šta treba da se uradi": "What needs to be done", "Program": "Course", "Dolazak": "Arrival", "Odlazak": "Departure",
	"Datum proslave": "Date of the party", "Mesto": "Place", "Šta ti treba": "What do you need", "Pošalji": "Send", "Pošalji rezervaciju": "Send the booking",
	"Pošalji porudžbinu": "Send the order", "Pošalji zahtev": "Send the request", "Pošalji prijavu": "Send the sign-up", "Pošalji poruku": "Send the message",
}

// enForm: the labels and the button of a form in English where the words are
// known (the field names stay, so the owner gets the same fields)
func enForm(h string) string {
	h = formTextRe.ReplaceAllStringFunc(h, func(m string) string {
		inner := html.UnescapeString(m[1 : len(m)-1])
		k := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(inner), "*"))
		if e, ok := gEN[k]; ok {
			return ">" + html.EscapeString(strings.Replace(inner, k, e, 1)) + "<"
		}
		return m
	})
	return h
}
