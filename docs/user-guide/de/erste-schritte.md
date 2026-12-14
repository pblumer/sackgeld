# Sackgeld – Erste Schritte

*Dein Geld. Deine Ziele. Deine Zukunft.*

Diese Anleitung beschreibt Sackgeld in der Beta-Version `0.1.0-beta.1`. Begriffe in **Fettschrift** sind
genau so in der App beschriftet. English version: [../en/getting-started.md](../en/getting-started.md).

## Was ist Sackgeld?

Sackgeld ist eine App, in der eine Familie das Taschengeld ihrer Kinder aufzeichnet. **Sackgeld ist keine Bank
und bewegt kein echtes Geld. Es zeichnet auf, was eure Familie vereinbart.** Wenn ihr Geld übergebt, etwas
kauft oder spart, haltet ihr das in Sackgeld fest – das echte Geld bewegt ihr selbst.

Jede Buchung wird in einem Journal gespeichert, das nicht nachträglich verändert werden kann. Fehler werden
mit einer Gegenbuchung korrigiert; die ursprüngliche Buchung bleibt sichtbar.

## Die drei Orte für Geld

| Ort | Bedeutung |
|---|---|
| **Taschengeldkonto** (kurz **Konto**) | Geld, das die Eltern für das Kind verwalten. Hierhin fliesst das Taschengeld. |
| **Portemonnaie** | Bargeld, das das Kind selbst hat. |
| **Gespart** / **Sparziele** | Geld, das für ein Ziel zur Seite gelegt ist. Es gehört weiterhin dem Kind. |

- **Gesamtvermögen** = Taschengeldkonto + Portemonnaie + Gespart.
- **Frei verfügbar** = Taschengeldkonto ohne reservierte Beträge + Portemonnaie. Gespartes zählt nicht dazu.
- **Reserviert** ist Geld, das für eine genehmigte Anfrage zurückgehalten wird (siehe «Anfragen»).
- Geld zwischen diesen Orten zu verschieben (z. B. Bargeld auszahlen oder sparen) ist eine **Umbuchung**: Das
  Gesamtvermögen bleibt gleich, und es zählt weder als Einnahme noch als Ausgabe.

Beträge werden in CHF erfasst, z. B. `12.50`. Die Anzeige verwendet Schweizer Schreibweise (CHF 1’234.50).

## Für Eltern

### 1. Familie einrichten (einmaliger Einrichtungslink)

1. Die Person, die Sackgeld betreibt, erstellt einen Einrichtungslink (`sackgeld-admin setup-link`, siehe
   [Installation](../../operations/installation.md)). Der Link gilt 24 Stunden und nur einmal.
2. Öffne den Link. Auf der Seite **Familie einrichten** gibst du **Name der Familie**, **Dein Anzeigename** und
   optional **Name des Geräts** ein.
3. Tippe auf **Passkey erstellen und Familie anlegen**. Dein Gerät fragt nach Fingerabdruck, Gesicht oder
   Geräte-PIN. Ein Passkey ersetzt das Passwort; er bleibt auf deinem Gerät oder in deinem Passwort-Manager.

Passkeys funktionieren nur über HTTPS (oder lokal über `http://localhost`) und brauchen JavaScript.

### 2. Wiederherstellungscodes sichern

Direkt nach dem Einrichten zeigt Sackgeld zehn **Wiederherstellungscodes**. Sie werden nur einmal angezeigt.
Drucke sie aus oder speichere sie im Passwort-Manager (**Codes kopieren**) und bestätige mit **Ich habe die
Codes gesichert**. Jeder Code funktioniert nur einmal. Wer einen Code kennt, kann sich als du anmelden.

Unter **Einstellungen › Sicherheit** siehst du, wie viele Codes noch unbenutzt sind. Sind es weniger als drei,
erinnert Sackgeld daran. **Neue Codes erstellen** macht alle alten Codes ungültig.

### 3. Kind hinzufügen und Gerät verbinden

1. **Einstellungen › Kind hinzufügen**: **Anzeigename** (ein Vorname oder Spitzname genügt) und ein Bild
   wählen. Ist **Alle Eltern haben Zugriff** angekreuzt, sehen alle Eltern das Kind.
2. Danach öffnet sich **Gerät verbinden**. Tippe auf **QR-Code erstellen**. Der Code gilt 15 Minuten und nur
   einmal. Statt des QR-Codes kannst du den Link kopieren und auf sicherem Weg weitergeben.
3. Das Kind scannt den Code mit seinem Gerät und tippt auf **Passkey erstellen**.
4. Kann das Gerät keine Passkeys: **Dieses Gerät kann keine Passkeys?** › **Ohne Passkey verbinden**. Dann wird
   ein geheimer Geräteschlüssel nur in diesem Browser gespeichert. Wird der Browserspeicher gelöscht oder meldet
   sich das Kind ab, braucht es einen neuen QR-Code.

Später geht das über **Kinder** › Kind › **Profil & Geräte** › **Gerät verbinden**.

Kinder haben keine E-Mail-Adresse, kein Passwort und keine Wiederherstellungscodes. Sackgeld fragt nur nach
einem Anzeigenamen und einem Bild.

### 4. Regelmässiges Taschengeld

Kind öffnen › **Taschengeld** › **Neue Taschengeld-Regel**:

- **Bezeichnung**, **Betrag**, **Wie oft?** (**Wöchentlich**, **Alle zwei Wochen**, **Monatlich**),
  **Wochentag** bzw. **Tag im Monat**, **Ab**, optional **Bis**, **Bezahlt von**.
- Das Taschengeld wird am Zahltag um 6 Uhr (Zeitzone Europe/Zurich) auf das Taschengeldkonto gebucht.
- Hat ein Monat weniger Tage, wird am letzten Tag bezahlt.
- Verpasste Zahlungen (z. B. weil der Server aus war) werden nachgeholt, aber nie doppelt.
- **Pausieren** / **Fortsetzen**: Beim Fortsetzen nach einer Pause wird nichts nachbezahlt.
- **Regel bearbeiten**: Änderungen gelten für künftige Zahlungen. Bisherige Zahlungen bleiben unverändert.
- **Beenden**: Es werden keine weiteren Zahlungen ausgeführt.
- Mehrere Regeln pro Kind sind möglich, z. B. von verschiedenen Eltern.

Einmalige Beträge erfasst du mit **Gutschreiben**: **Einzahlung**, **Geschenk**, **Belohnung**,
**Taschengeld (manuell)** oder **Anfangsbestand**, wahlweise auf das **Taschengeldkonto** oder ins
**Portemonnaie (Bargeld übergeben)**. Der **Anfangsbestand** ist für Geld, das schon vor Sackgeld da war; er zählt
nicht als Einnahme.

### 5. Bargeld

- **Bar auszahlen**: Du gibst Bargeld aus dem Taschengeldkonto. Geld wandert vom Taschengeldkonto ins
  Portemonnaie; das Gesamtvermögen bleibt gleich.
- **Bargeld zurück**: Bargeld wird zurück auf das Taschengeldkonto gelegt.
- **Bar ausgegeben** / **Bar erhalten**: Ausgaben und Einnahmen mit Bargeld. Meist erfasst das Kind diese selbst.

### 6. Portemonnaie zählen (Abgleich)

**Portemonnaie zählen**: Bargeld zählen, Betrag eingeben, **Vergleichen**. Der erfasste Betrag wird erst nach dem
Zählen angezeigt, damit das Ergebnis nicht beeinflusst wird.

- **Passt genau!** – fertig.
- Bei einer **Differenz** zuerst prüfen, ob etwas vergessen wurde (**Vergessene Ausgabe erfassen** /
  **Vergessene Einnahme erfassen**), dann nochmals zählen.
- Sonst einen **Grund für den Abgleich** eingeben und **Differenz als Abgleich buchen**. Der
  **Portemonnaie-Abgleich** wird separat angezeigt und nicht als Ausgabe gezählt.

### 7. Käufe, Rückerstattungen und Korrekturen

- **Kauf erfassen**: Für Käufe, die die Eltern für das Kind bezahlt haben. **Bezahlt aus** dem Taschengeldkonto
  oder einem Sparziel. Optional mit Kategorie und Foto des Belegs.
- **Beleg**: JPEG oder PNG. Das Bild wird neu gespeichert, Standortdaten werden entfernt.
- **Rückerstattung**: In der Buchung › **Rückerstattung erfassen** (höchstens der noch offene Betrag).
- **Korrigieren oder stornieren**: In der Buchung. **Buchungen werden nie gelöscht.** Eine Korrektur storniert
  die Buchung und erfasst sie mit dem **Richtigen Betrag** neu; **Stornieren** macht sie vollständig rückgängig.
  Beides verlangt einen **Grund** und bleibt im **Verlauf** sichtbar.

Nur Eltern können korrigieren und stornieren. Ein Kind kann für eigene Bar-Ausgaben eine Rückerstattung erfassen.

### 8. Anfragen genehmigen

Kinder können Anfragen senden: **Bargeld auszahlen**, **Etwas kaufen** oder **Mit Sparziel kaufen**. Offene
Anfragen erscheinen unter **Anfragen** (mit Zähler) und als Mitteilung.

1. **Genehmigen** oder **Ablehnen** (optional mit **Notiz**).
2. Beim Genehmigen wird der Betrag **reserviert**. Reserviertes Geld kann nicht anderweitig verwendet werden.
3. Nach der Übergabe bzw. dem Kauf: **Tatsächlicher Betrag** eingeben und **Erledigt – jetzt buchen**. Weicht der
   Betrag ab, zuerst **Genehmigten Betrag ändern**.
4. **Genehmigung zurückziehen** gibt die Reservierung wieder frei.

Anfragen laufen nach 14 Tagen ab; eine Genehmigung setzt die Frist neu auf 14 Tage. Danach wird die Reservierung
automatisch freigegeben.

### 9. Weiteren Elternteil hinzufügen

**Einstellungen › Elternteil einladen**: Unter **Zugriff auf** die Kinder auswählen, **Einladung erstellen**.
Die Einladung gilt 72 Stunden und nur einmal. Behandle den Link wie einen Schlüssel. Die eingeladene Person
öffnet ihn, wählt **Der Familie beitreten**, erstellt einen Passkey und erhält eigene Wiederherstellungscodes.

Unter **Wer verwaltet wen?** legst du fest, welcher Elternteil welches Kind sieht und verwaltet. Unter
**Mitglieder** kannst du Personen **Deaktivieren**: Alle Geräte werden abgemeldet, die Buchungen bleiben erhalten.
Der letzte aktive Elternteil kann nicht entfernt werden.

### 10. Weitere Einstellungen

- **Kategorien**: eigene Kategorien anlegen oder **Ausblenden** (bisherige Buchungen behalten sie).
- **Protokoll**: sicherheitsrelevante und finanzielle Aktionen der letzten Zeit (wer, was, wann, Ergebnis).
- **Profil**: Name, Bild, **Sprache** (Deutsch (Schweiz) / English), **Darstellung** (**Automatisch**, **Hell**,
  **Dunkel**).

## Für Kinder

Hallo! In Sackgeld siehst du, wie viel Geld du hast und wofür du sparst.

- **Übersicht**: Ganz oben steht dein **Gesamtvermögen**. Darunter siehst du dein **Konto** (das Geld, das deine
  Eltern für dich aufbewahren), dein **Portemonnaie** (dein Bargeld) und was du **Gespart** hast.
- **Bar ausgegeben**: Du hast mit deinem Bargeld etwas bezahlt? Trag es hier ein.
- **Bar erhalten**: Du hast Bargeld bekommen, z. B. von den Grosseltern? Trag es hier ein. Wenn es ein Geschenk
  ist, setz das Häkchen bei **Es ist ein Geschenk**.
- **Portemonnaie zählen**: Zähl dein Bargeld und gib den Betrag ein. Sackgeld sagt dir, ob es stimmt.
- **Sparen**: Hier sind deine **Sparziele**. Mach ein **Neues Sparziel** und leg mit **Sparen** Geld vom Konto
  dazu. Mit **Freigeben** kommt Geld zurück auf dein Konto. Gespartes Geld gehört weiterhin dir.
- **Automatisch sparen**: Bei jedem Taschengeld wird ein Teil von selbst zu deinem Ziel gelegt – als fester
  Betrag oder in Prozent.
- **Sparrechner**: Probier aus, wie schnell du dein Ziel erreichst. Dabei wird nichts gebucht.
- **Wunschliste**: Sammle Wünsche. Aus einem Wunsch kannst du jederzeit ein Sparziel machen.
- **Anfrage senden**: Frag deine Eltern, ob sie dir Bargeld auszahlen oder etwas für dich kaufen. Wenn sie Ja
  sagen, wird das Geld für dich zur Seite gelegt.
- **Verlauf**: Hier steht alles, was passiert ist. Nichts wird gelöscht.
- **Profil**: Hier kannst du Sprache und Darstellung wählen und Push-Mitteilungen einschalten.

Gerät verloren oder neues Handy? Frag deine Eltern nach einem neuen QR-Code.

## Mitteilungen und Push

Die Glocke oben zeigt **Mitteilungen**, z. B. neue Anfragen, erhaltenes Taschengeld oder ein erreichtes
Sparziel. **Alle gelesen** markiert alles als gelesen.

**Push-Mitteilungen** schaltest du pro Gerät unter **Profil › Push-Mitteilungen › Aktivieren** ein.
Push-Mitteilungen enthalten keine Beträge oder Namen, nur einen allgemeinen Hinweis. Auf iPhone und iPad muss
Sackgeld zuerst installiert und vom Home-Bildschirm geöffnet werden. Mitteilungen sind nie die Grundlage für
Kontostände – massgebend ist immer die Anzeige in der App.

## Auswertungen

**Auswertungen** erreichen Kinder über **Profil › Auswertungen**. In der Übersicht eines Kindes führt
**Mehr Auswertungen** dorthin, sobald der Kasten **Gut zu wissen** angezeigt wird. Sie zeigen für einen
**Zeitraum** (**Diese Woche**,
**Dieser Monat**, **Letzter Monat**, **Dieses Jahr**, **Alles** oder **Eigener Zeitraum**): **Einnahmen**,
**Ausgaben**, **Gespart**, **Ausgaben nach Kategorie**, **Einnahmen nach Herkunft** sowie Diagramme zu Vermögen
und Ausgaben. Umbuchungen wie Barauszahlungen oder Sparen zählen nicht als Einnahmen oder Ausgaben;
Portemonnaie-Abgleiche werden separat ausgewiesen.

## Export und Familie löschen

- **Daten exportieren** (unter Profil bzw. Einstellungen): **Buchungen (CSV)** für Tabellenprogramme; Eltern
  zusätzlich **Buchungen von {Name} (CSV)** pro Kind und **Ganze Familie (JSON)** – vollständig,
  maschinenlesbar, ohne Sicherheitsschlüssel. Exporte enthalten Finanzdaten deiner Kinder. Bewahre sie sicher auf.
- **Familie löschen** (nur Eltern, unter Einstellungen): löscht alle Buchungen, Sparziele, Anfragen und Regeln,
  alle Mitglieder, Geräte und Passkeys sowie alle Belege und Bilder. Zur Bestätigung musst du den Familiennamen
  eingeben. **Das kann nicht rückgängig gemacht werden.** Exportiere die Daten vorher. Hinweis: In
  Datensicherungen der Betreiberin bzw. des Betreibers bleiben die Daten bis zu deren Ablauf erhalten.

## Gerät verloren / Zugang wiederherstellen

- **Gerät eines Kindes verloren**: Kind › **Profil & Geräte** › beim Gerät **Entfernen**. Es ist sofort
  abgemeldet. Danach einen neuen QR-Code erstellen.
- **Eigenes Gerät verloren, du hast noch ein anderes**: **Einstellungen › Sicherheit** › beim verlorenen Gerät
  **Entfernen**, dann **Überall sonst abmelden**.
- **Kein Gerät mehr**: Auf der Anmeldeseite **Passkey verloren? Mit Wiederherstellungscode anmelden**. Nach der
  Anmeldung mit einem Code öffnet sich **Sicherheit**: **Passkey auf diesem Gerät hinzufügen**, das verlorene
  Gerät **Entfernen** und **Neue Codes erstellen**.
- **Keine Codes und kein Gerät mehr**: Ein anderer Elternteil der Familie kann dich unter **Mitglieder**
  deaktivieren und neu einladen. Ohne weiteren Elternteil gibt es in der Beta keinen anderen Weg zurück.
- **Weiteres eigenes Gerät**: **Sicherheit › Anderes Gerät verbinden** (QR-Code, 15 Minuten gültig) oder
  **Passkey auf diesem Gerät hinzufügen**.

## Datenschutz in Kürze

- Kinder brauchen nur einen Anzeigenamen und ein Bild. Keine E-Mail, Telefonnummer, Geburtsdatum oder Adresse.
- Keine Werbung, kein Tracking, keine externen Dienste. Alle Dateien liefert der eigene Server aus.
- Kinder sehen nur ihre eigenen Daten; Eltern nur die Kinder, denen sie zugeordnet sind.
- Push-Mitteilungen sind freiwillig und enthalten keine Beträge oder Namen. Sie laufen über den Push-Dienst des
  Browser-Herstellers.
- Bei Links in der Wunschliste ruft der Server die Seite nie selbst ab.
- Details: [Datenschutz-Architektur (englisch)](../../architecture/privacy.md).

## Ohne Internet

Sackgeld braucht eine Internetverbindung, um Kontostände anzuzeigen und Einträge zu speichern.

- Geht die Verbindung verloren, bleibt die geöffnete Seite sichtbar, oben erscheint
  **Offline – Anzeigen können veraltet sein, Speichern ist nicht möglich.** und die Speichern-Knöpfe sind gesperrt.
- Öffnest du ohne Verbindung eine neue Seite, erscheint **Keine Verbindung** mit **Erneut versuchen**.
- Es wird nichts im Hintergrund gespeichert oder später gesendet. Erfasse den Eintrag, sobald du wieder online bist.

## App installieren

**App installieren** (unter Profil bzw. Einstellungen) erklärt die Schritte für iPhone/iPad (Safari: Teilen ›
**Zum Home-Bildschirm**), Android (Chrome: Menü ⋮ › **App installieren**) und Computer (Chrome oder Edge:
Installieren-Symbol in der Adressleiste).
