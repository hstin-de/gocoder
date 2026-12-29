# Wie zuverlässig findet Gocoder den richtigen Ort?

**Stand vom 29. Dezember 2026** · Vergleich der lokalen v2 mit dem Git-Stand `9d6c394` auf derselben Weltdatenbank

Bei einer deutschsprachigen Suche nach dem vollständigen Namen von 1.874 Orten in Deutschland, Österreich und der Schweiz steht der gesuchte Ort jetzt **1.808-mal an erster Stelle**. Vor den Änderungen gelang das 1.597-mal. Wer zehn Vorschläge zur Auswahl sieht, findet den Ort in 1.871 Fällen. Bei den drei übrigen Suchen lässt sich die gesuchte Orts-ID weiter unten in der Liste nachweisen.

Der größte Fortschritt zeigt sich bei vertauschten Buchstaben. Mit „Cuxahven“ lieferte der alte Stand keinen einzigen Vorschlag. Jetzt erscheint Cuxhaven als erster Treffer. Bei „Erlnagen“ verdrängt Erlangen den früheren Spitzenreiter Erlenhagen. Weltweit bleibt das Löschen eines Buchstabens die schwierigste der vier untersuchten Fehlerarten.

Alle Ergebnisse beziehen sich auf die beiden lokalen Programmstände und dieselbe Datenbank. Die Messung erfasst weder die Latenz eines öffentlichen Webdienstes noch das Verhalten auf anderer Serverhardware.

## Was bedeutet ein richtiger Treffer?

Jeder Testfall beginnt mit einer Orts-ID aus der Datenbank. Die Suche erhält einen Namen oder einen daraus abgeleiteten Suchtext und die gewünschte Sprache. Die ID bleibt der Suche unbekannt. Für die Auswertung zählt die Position genau dieser ID. Zwei Orte mit gleichem Namen und verschiedenen IDs sind verschiedene Ergebnisse.

* **Platz 1** misst, wie oft eine Anwendung den ersten Vorschlag direkt übernehmen könnte.
* **Top 3 und Top 10** zeigen, wie oft der Nutzer den Ort in einer kurzen Liste auswählen könnte.
* **Leere Antwort** bedeutet, dass es gar keinen Vorschlag gibt. Bei einer gefüllten Liste kann der gewünschte Ort trotzdem fehlen.
* **Gewinn und Verlust** beziehen sich auf dieselbe Anfrage in beiden Versionen. Ein Gewinn bedeutet, dass der Zielort neu auf Platz 1 steht. Ein Verlust bedeutet, dass er diesen Platz abgibt.

Die beiden Tests zu „Burgdorf“ verdeutlichen eine Grenze. Eine Anfrage zielt auf das deutsche Burgdorf, die andere auf das schweizerische. Beide übermitteln denselben Text und dieselbe Sprache. Ohne weitere Ortsangabe kann die Suche nur einen der beiden Orte zuerst nennen. Die Trefferquote beschreibt deshalb, wie zuverlässig die jeweilige Ausgangs-ID wiedergefunden wird. Sie ist keine Schätzung der Zufriedenheit realer Nutzer.

## Deutschland, Österreich und Schweiz

Die Auswahl enthält alle 1.874 Einträge mit Ländercode DE, AT oder CH und einer gespeicherten Bevölkerung von 10.000 bis einschließlich 40 Millionen. Dazu gehören auch Stadtteile. Benutzt wurde der Name für `lang=de`. Fehlt eine eigene deutsche Übersetzung, übernimmt die Suche den lokalen Namen.

| Gebiet | Fälle | Platz 1 vorher | Platz 1 jetzt | Top 3 jetzt | Top 10 jetzt |
| --- | ---: | ---: | ---: | ---: | ---: |
| Deutschland | 1.639 | 1.400 | 1.583 | 1.631 | 1.637 |
| Österreich | 93 | 72 | 88 | 90 | 92 |
| Schweiz | 142 | 125 | 137 | 142 | 142 |
| Zusammen | 1.874 | 1.597 | 1.808 | 1.863 | 1.871 |

Die Quote auf Platz 1 steigt von **85,2 auf 96,5 Prozent**. Hinter dem Nettogewinn von 211 stehen 214 gewonnene und drei verlorene erste Plätze. Von den 66 Zielen, die jetzt weiter hinten stehen, haben 58 genau denselben angezeigten Namen wie der Spitzenreiter. Für diese Treffer sind Land und Region in der Vorschlagsliste besonders wichtig.

### Was sich in einzelnen Listen geändert hat

* **Wien** lag hinter Vientiane. Heute gewinnt der sichtbare volle Name. Der bisherige erste Treffer stammte aus Laos. Ein passender Anfang eines anderen Namens konnte früher zu stark ins Gewicht fallen.
* **Rosenheim** in Bayern und ein slowakischer Eintrag mit deutschem Anzeigenamen „Rosenheim“ lagen nach einer ersten Änderung nur drei Punkte auseinander. Der slowakische Eintrag hatte die höhere Einwohnerzahl. Der örtliche Name gibt bei dieser engen Konkurrenz jetzt den Ausschlag. Ähnlich verhält es sich bei **Neustadt an der Donau** und einem ungarischen Namensvetter.
* **Burgdorf** und **Münsingen** in der Schweiz stehen jetzt jeweils an zweiter Stelle hinter ihrem deutschen Namensvetter. Bei **Brühl** steht der Ort im Rhein-Erft-Kreis vor dem im Rhein-Neckar-Kreis. Das sind sämtliche drei verlorenen ersten Plätze in dieser Teilprüfung. In allen drei Fällen gewinnt der größere namensgleiche Ort.
* **Kōchi** in Japan bleibt bei einer Suche mit Längenzeichen vor Kochi in Indien. In einem verworfenen Versuch, Übersetzungen allgemein schwächer zu gewichten, ging diese Unterscheidung im Ergebnis verloren.

### Die drei Ziele außerhalb der ersten zehn

Für diese drei Fälle wurde die vollständige Ausgabe separat abgefragt. Die normale Qualitätsmessung endet nach zehn Vorschlägen.

| Eingabe | Gesuchter Ort | OSM-ID | Platz | Erster Treffer |
| --- | --- | ---: | ---: | --- |
| Neustadt | Wels, Oberösterreich | 3222332207 | 11 von 128 | Neustadt, Slowakei |
| Neustadt | Hamburg | 240061716 | 12 von 128 | Neustadt, Slowakei |
| Salem | Bodenseekreis, Baden-Württemberg | 12392202932 | 117 von 237 | Salem, Indien |

Ein größerer Index allein würde diese drei Fälle kaum verbessern. Die Orte sind bereits unter der richtigen Eingabe vorhanden. Bei „Salem“ konkurriert der Eintrag am Bodensee mit 11.345 gespeicherten Einwohnern unter anderem mit einer indischen Stadt mit 831.038 Einwohnern. Ein ausdrücklich gewähltes Land oder ein Suchgebiet könnte diese Reihenfolge gezielt verändern. Die aktuelle API benutzt `lang` für die Anzeigesprache. Es gibt keinen automatischen Länderfilter für deutschsprachige Anfragen.

## Wie viel muss man eintippen?

Für jeden Namen wurden die ersten drei, vier und sechs Unicode-Zeichen geprüft. Der Name muss länger als der verwendete Anfang sein. Endet der Ausschnitt auf einem Leerraum, entfällt dieser Fall. Dadurch haben die Zeilen unterschiedliche Grundgesamtheiten.

| Eingabe in der DACH-Auswahl | Fälle | Platz 1 vorher | Platz 1 jetzt | Top 10 jetzt |
| --- | ---: | ---: | ---: | ---: |
| 3 Zeichen | 1.864 | 102 | 204 (10,9 %) | 829 (44,5 %) |
| 4 Zeichen | 1.739 | 422 | 642 (36,9 %) | 1.474 (84,8 %) |
| 6 Zeichen | 1.455 | 912 | 988 (67,9 %) | 1.386 (95,3 %) |

Nach vier Zeichen steht gut ein Drittel der gesuchten Orte ganz oben. Mehr als vier Fünftel sind in den ersten zehn sichtbar. Für eine Oberfläche, die während des Tippens Vorschläge anbietet, ist deshalb auch die Reihenfolge hinter dem ersten Treffer wichtig. Kurze Anfänge sollte eine Anwendung nicht ungefragt in einen ausgewählten Ort umwandeln.

## Was bei Schreibfehlern passiert

Die Prüfung verändert genau eine Stelle in der Mitte eines mindestens fünf Zeichen langen Namens. Ein Buchstabe wird gelöscht, verdoppelt, durch ein „x“ ersetzt oder mit seinem linken Nachbarn vertauscht. Beim Ersetzen werden nur lateinische Kleinbuchstaben außer „x“ verwendet. Für einen Tausch müssen die beiden Buchstaben verschieden sein. Das ergibt kontrollierte Tests für vier Fehlerarten. Fehler am Wortanfang, mehrere gleichzeitige Fehler und eine echte Verteilung von Tastaturfehlern sind damit nicht abgedeckt.

| DACH | Fälle | Platz 1 vorher | Platz 1 jetzt | Top 10 jetzt | Ohne Vorschlag jetzt |
| --- | ---: | ---: | ---: | ---: | ---: |
| Buchstabe fehlt | 1.707 | 910 | 1.308 | 1.453 | 3 |
| Buchstabe doppelt | 1.707 | 1.265 | 1.602 | 1.676 | 3 |
| Buchstabe ersetzt | 1.687 | 1.133 | 1.549 | 1.636 | 27 |
| Buchstaben vertauscht | 1.572 | 759 | 1.482 | 1.549 | 0 |

Bei Vertauschungen steigt die Quote auf Platz 1 von 48,3 auf 94,3 Prozent. Die Zahl der leeren Antworten sinkt von 167 auf null. In 23 Fällen fehlt die Ziel-ID weiterhin unter den ersten zehn Vorschlägen. Die Unterscheidung ist wichtig, weil eine Anwendung auch mit einer gefüllten Trefferliste den gesuchten Ort verfehlen kann.

## Weltweite Stichprobe

Die weltweite Auswahl umfasst 10.697 Einträge. Aus fünf Größenklassen werden jeweils 2.000 Orte gleichverteilt ohne Zurücklegen gezogen. Hinzu kommen alle 697 Einträge zwischen einer und 40 Millionen Einwohnern. Der feste Zufallsstartwert 20261229 macht die Auswahl auf derselben Datei wiederholbar. Die gleich großen Gruppen geben auch kleinen Orten ausreichend Gewicht. Sie entsprechen weder der Größenverteilung der Datenbank noch dem tatsächlichen Suchverkehr.

| Bevölkerung laut Datensatz | Fälle | Deutscher Vollname auf Platz 1 vorher | Platz 1 jetzt | Top 10 jetzt |
| --- | ---: | ---: | ---: | ---: |
| Keine positive Angabe | 2.000 | 1.149 | 1.209 | 1.728 |
| 1 bis 999 | 2.000 | 1.199 | 1.266 | 1.771 |
| 1.000 bis 9.999 | 2.000 | 1.408 | 1.713 | 1.971 |
| 10.000 bis 99.999 | 2.000 | 1.661 | 1.832 | 1.993 |
| 100.000 bis 999.999 | 2.000 | 1.816 | 1.929 | 1.997 |
| 1 bis 40 Millionen | 697 | 643 | 693 | 697 |
| Zusammen | 10.697 | 7.876 | 8.642 | 10.157 |

In der größten Gruppe liegen alle vier verbliebenen Abweichungen auf Platz 2. Es geht um Fuzhou, Suzhou, Yulin und Hyderabad in Pakistan. Die drei chinesischen Namen kommen in der deutschen Anzeige jeweils mehrfach vor. Bei Hyderabad steht der indische Ort vor dem pakistanischen. Mit der lokalen Schreibweise steht bei allen 697 Einträgen die richtige ID oben.

Die Lücke ist bei kleinen Orten wesentlich größer. Von den 540 Zielen außerhalb der ersten zehn fallen 501 in die beiden Gruppen ohne Einwohnerangabe oder mit weniger als 1.000 Einwohnern. Bei 75 von 10.697 deutschen Vollnamen geht ein bisheriger erster Platz verloren, während 841 hinzukommen. Für künftige Änderungen lohnt sich daher eine getrennte Auswertung nach Ortsgröße.

| Weltweite Eingaben mit deutscher Ausgabe | Fälle | Platz 1 vorher | Platz 1 jetzt | Top 10 jetzt | Ohne Vorschlag jetzt |
| --- | ---: | ---: | ---: | ---: | ---: |
| 3 Zeichen | 9.778 | 638 | 1.306 | 3.691 | 0 |
| 4 Zeichen | 9.217 | 1.814 | 2.544 | 5.334 | 0 |
| 6 Zeichen | 7.120 | 3.303 | 3.477 | 5.641 | 0 |
| Buchstabe fehlt | 8.962 | 2.493 | 4.501 | 5.857 | 1.009 |
| Buchstabe doppelt | 8.962 | 3.671 | 6.060 | 7.235 | 1.269 |
| Buchstabe ersetzt | 7.572 | 3.262 | 5.700 | 6.870 | 149 |
| Buchstaben vertauscht | 8.063 | 1.912 | 6.299 | 7.532 | 1 |

Die weltweite und die DACH-Auswahl überschneiden sich. Pro Ort werden außerdem der örtliche Name und die Ausgaben für Deutsch, Englisch, Französisch, Spanisch, Italienisch, Niederländisch, Portugiesisch, Russisch und Chinesisch geprüft. Mehrere Sprachen können denselben Namen liefern. Insgesamt entstehen je Version **197.115 Testfälle mit 178.570 verschiedenen Kombinationen aus Suchtext und Sprache**. Eine einzige Gesamtquote würde die vielfach wiederholten Vollnamen übergewichten.

Die [Auswertung als CSV](suchqualitaet.csv) enthält auch die Ergebnisse für alle Sprachvarianten. In den Zeilen `full_de` ist die deutsche Vollnamensuche zusätzlich nach Einwohnerklasse oder Land aufgeteilt. Die Spalten `old1`, `old3`, `old10` und ihre Entsprechungen mit `new` zählen jeweils alle Treffer bis zur angegebenen Position einschließlich. `gain1` und `loss1` dokumentieren Änderungen am ersten Platz. `old_empty` und `new_empty` zählen vollständig leere Antworten.

## Wie der Index geprüft und korrigiert wurde

Die Weltdatenbank enthält 4.597.196 Orte. Ihr komprimiertes Wörterbuch speichert Anfangsteile benachbarter Wörter gemeinsam. Zu jedem Schlüssel gehört ein Bereich mit Verweisen auf Orte. Ein Test liest alle Schlüssel der Reihe nach und vergleicht Startposition und Länge jedes Bereichs mit dem Ergebnis der direkten Suche. Bei **4.114.960 Schlüsseln und 6.409.959 Verweisen** stimmten die Bereiche überein.

Eine zweite Prüfung beginnt bei jedem Ortsdatensatz. Sie fragt für den örtlichen Namen und jede separat gespeicherte Übersetzung, ob der passende Wörterbucheintrag auch wirklich auf diese Orts-ID verweist. Damit lässt sich eine Lücke entdecken, die beim reinen Durchlaufen des Wörterbuchs unsichtbar bleibt.

| Namensart | Gelesen | Leer | Durch Bereinigung verändert | Exakter Verweis fehlte | Nach Korrektur offen |
| --- | ---: | ---: | ---: | ---: | ---: |
| Örtliche Namen | 4.597.196 | 0 | 2.036 | 2.020 | 0 |
| Übersetzungen | 1.036.134 | 1 | 249 | 245 | 0 |

Jede nicht leere ursprüngliche Schreibweise war im Wörterbuch vorhanden. Die API schreibt Anfragen klein, fasst Leerraum zusammen, entfernt ihn an den Rändern und vereinheitlicht Unicode-Zeichen in NFC. In der Datei steht etwa zwischen „Green“ und „Oak“ ein geschütztes Leerzeichen. Eine Tastatur liefert dort meist ein gewöhnliches Leerzeichen. Ein weiterer Fall ist „Heidchen“ mit einem Leerzeichen am Ende. Die Suche konnte solche Orte bisweilen noch über Wortanfänge oder Ähnlichkeit finden. Es fehlte aber der verlässliche exakte Verweis für die bereinigte Eingabe.

Beim Öffnen der Datenbank ergänzt der Leser jetzt die abweichenden Schreibweisen im Arbeitsspeicher. Die Datei und die ursprünglichen Anzeigenamen bleiben erhalten. Bei allen 2.265 ergänzten Zuordnungen hat der Test zusätzlich die vollständige Ergebnisliste gelesen und die betreffende ID jeweils genau einmal gefunden. Die Prüfung umfasst die gespeicherten Namen. Sie sagt nichts über Schreibweisen aus, die schon in der Datenquelle fehlen.

## Wie Gocoder die Reihenfolge festlegt

1. **Schreibweisen sammeln.** Die Suche prüft die eingegebene Form zuerst und ergänzt begrenzt weitere Schreibweisen. Dazu gehören Leerzeichen und Bindestriche, Varianten von „Sankt“ sowie „ae“, „oe“ und „ue“. Bei einfacher lateinischer Eingabe helfen zusätzliche Schlüssel, beispielsweise für „Munchen“ und „São Paulo“. Wer ausdrücklich „Köl“ eingibt, grenzt die Auswahl stärker ein.
2. **Kandidaten zusammenführen.** Exakte Schlüssel werden vor bloßen Wortanfängen verarbeitet. Dieselbe Orts-ID darf nur einmal in die Liste. Verschiedene IDs mit gleichem Namen bleiben auswählbar. `found` zählt alle verschiedenen Treffer vor dem Abschneiden auf die gewünschte Anzahl.
3. **Bedeutung und Namensübereinstimmung bewerten.** Zum gespeicherten Rang kommt für 1.000 bis 50 Millionen Einwohner ein logarithmischer Beitrag. Eine Verzehnfachung bringt etwa 50 Punkte. Die Bewertung unterscheidet den angezeigten Namen, den örtlichen Namen, weitere Übersetzungen und sonstige Aliasse. Mehrere exakte Verweise, die mindestens die Hälfte der gesammelten Verweise ausmachen, deuten auf konkurrierende Vollnamen hin. In diesem Fall erhält ein exakt passender örtlicher Name 30 zusätzliche Punkte. Bei ein oder zwei ASCII-Zeichen werden exakte und beginnende Namen gleich behandelt. Bei gezielten Tippkorrekturen gilt der Ortsnamenbonus ebenfalls.
4. **Tippfehler gezielt prüfen.** Ohne exakten Treffer und bei weniger als zehn verschiedenen Vorschlägen prüft die Suche benachbarte Vertauschungen für 4 bis 32 Zeichen. Bei ASCII-Eingaben mit 3 bis 16 Zeichen probiert sie zusätzlich einen fehlenden, überzähligen oder ersetzten Buchstaben. Der Zeichenvorrat umfasst a bis z, Leerzeichen und Bindestrich. Danach kann die Suche über gemeinsame Dreiergruppen von Zeichen helfen. Bei bereits zahlreichen Präfixtreffern entfällt die aufwendige Korrektur. Ein Tippfehler, der selbst einen gültigen Ortsnamen ergibt, bleibt daher schwierig.
5. **Stabil sortieren.** Eine höhere Punktzahl steht weiter oben. Bei gleicher Punktzahl entscheidet der angezeigte Name in Byte-Reihenfolge, danach die kleinere OSM-ID. Das ist deterministisch und entspricht keiner sprachspezifischen Wörterbuchsortierung. Die Ergebnisbegrenzung darf die Reihenfolge der verbleibenden Treffer nicht verändern.

Bei einzelnen Buchstaben von a bis z verwaltet die kompakte Version bis zu 256 Orte je Buchstabe mit hohem Grundrang. Die Anzahl verschiedener Treffer wird beim Öffnen separat ermittelt. Erst wenn die ausgelassenen Kandidaten selbst mit maximalem Namensbonus den letzten sichtbaren Treffer nicht mehr einholen können, genügt diese Vorauswahl. Bei möglichem Gleichstand wird der vollständige Suchweg verwendet.

Der Vergleich aller 26 Buchstaben mit vier Spracheinstellungen und drei Limits ergab 312 übereinstimmende Listen und Trefferzahlen. Für 15 weitere Eingaben, drei Spracheinstellungen und die Limits 1, 10, 100 sowie 101 entsprachen alle 180 Teillisten dem Beginn der vollständig sortierten Liste. Das prüft auch den Übergang von der begrenzten Auswahl zur vollständigen Sortierung.

## API, Laufzeiten und Speicher

Der HTTP-Test benutzt die echten Fiber-Handler im selben Prozess. Zehn Suchtexte decken Umlaute, verschiedene Unicode-Darstellungen, Übersetzungen, Leerzeichen, gleichnamige Orte und einen Tippfehler ab. Zu jeder vollständigen Antwort werden die ersten 1, 10, 100 und 101 Ergebnisse mit und ohne Cache verglichen. Dazu kommen 1.600 Anfragen in acht parallelen Testläufen unter dem Go-Race-Detector. Trefferzahlen, Inhalte, Reihenfolge und der erwartete Cache-Status stimmten überein. Bei 1.500 mit festem Startwert erzeugten Koordinaten waren die JSON-Antworten der Rückwärtssuche vor und nach den Änderungen bytegleich.

Für die folgenden Laufzeiten war die Datenbank bereits geöffnet. Nach einer Aufwärmrunde wurden pro Gruppe 520 Aufrufe nacheinander ausgeführt, jeweils mit deutscher Ausgabe und maximal zehn vollständig gelesenen Ergebnissen. Die erste Gruppe verwendet alle 26 lateinischen Buchstaben. Die zweite verwendet 13 Stadtnamen und die dritte je eine Vertauschung dieser Namen. Der Median beschreibt die Mitte der Messreihe. Bei p95 waren mindestens 95 Prozent der Aufrufe innerhalb der genannten Zeit fertig.

| Direkter Aufruf des v2-Lesers | Median vorher | Median jetzt | p95 vorher | p95 jetzt |
| --- | ---: | ---: | ---: | ---: |
| Einzelner Buchstabe | 679,8 µs | 5,7 µs | 1.900,3 µs | 8,9 µs |
| Vollständiger Stadtname | 12,1 µs | 7,2 µs | 1.206,8 µs | 18,3 µs |
| Buchstaben vertauscht | 272,7 µs | 27,1 µs | 1.805,1 µs | 449,2 µs |

Die Werte gelten für einen lokalen Ryzen 9 9900X unter Linux/amd64 mit Go 1.27.4. HTTP, Netzwerk, JSON-Ausgabe und der Ergebnis-Cache sind in diesen Zeiten ausgeschlossen. Der Messlauf mit wenigen wiederholten Namen kann besonders seltene und teure Suchtexte verfehlen. Eine Übertragung der Werte auf eine öffentliche API oder eine andere CPU wäre unzuverlässig.

Die Datei umfasst 307.376.128 Byte, rund 293,1 MiB. Bei einer separaten lokalen Messung dauerte das Öffnen mit Prüfung der Datei und Aufbau der Zusatzindizes rund 1,12 Sekunden. Direkt nach der Speicherbereinigung belegte der Prozess rund 362 MiB residenten Speicher einschließlich eingeblendeter Dateiseiten. Davon entfielen rund 31 MiB auf belegten Go-Heap. Das ist eine Momentaufnahme nach dem Start. Ein Lasttest mit vielen gleichzeitig laufenden vollständigen Anfragen kann höhere Werte ergeben.

## So lässt sich der Vergleich wiederholen

Die verwendete Datei heißt lokal `database/geocoder.new.goc`. Ihre SHA-256-Prüfsumme lautet `e7ddd3ad5f2cddac8b81c10316a38e878fa5bd0f25a30a028c5b12871ef1b557`. Bei einem anderen Datenstand ändern sich die Stichprobe und unter Umständen auch die erwarteten Namen im HTTP-Test. Die lokale Datei bleibt für die Suche unverändert. Verbesserungen des Generators bei Wikimedia-Gewichten und zusätzlichen OSM-Aliasnamen greifen erst beim Erzeugen einer neuen Datenbank.

Im Projektverzeichnis führen die folgenden Befehle die Prüfungen aus. Der vollständige Vergleich braucht zusätzlich Git, den alten Commit im lokalen Repository und Python ab 3.10. Die Rohdateien werden nur unter neuen Dateinamen angelegt.

```bash
export TEST_GOC="$PWD/database/geocoder.new.goc"
out=$(mktemp -d)
sha256sum "$TEST_GOC"
go vet ./...
env -u TEST_GOC go test -race -count=1 ./...
go test -race -parallel 8 -count=1 -run '^TestWorldHTTP$' .
QUALITY_CSV="$out/neu.csv" go test -timeout 15m -count=1 -v -run '^TestWorld' ./internal/goc
TEST_LATENCY=1 go test -count=1 -v -run '^TestWorldLatency$' ./internal/goc

mkdir "$out/alt"
git archive 9d6c394 | tar -x -C "$out/alt"
cp internal/goc/quality_test.go internal/goc/latency_test.go "$out/alt/internal/goc/"
(
  cd "$out/alt" || exit 1
  QUALITY_CSV="$out/alt.csv" go test -timeout 15m -count=1 -v -run '^TestWorldQuality$' ./internal/goc
  TEST_LATENCY=1 go test -count=1 -v -run '^TestWorldLatency$' ./internal/goc
)
python3 docs/compare_search.py "$out/alt.csv" "$out/neu.csv" > "$out/vergleich.csv"
diff -u docs/suchqualitaet.csv "$out/vergleich.csv"
```

Der [Stichprobentest](../internal/goc/quality_test.go) übergibt beiden Lesern direkt denselben kleingeschriebenen, an den Rändern getrimmten Suchtext. Bei 15 der 197.115 Fälle hätte die zusätzliche NFC- und Leerraumbereinigung der API die Eingabe geändert. Die [Abdeckungsprüfung](../internal/goc/coverage_test.go) verwendet die tatsächliche Bereinigung der API. Der [HTTP-Test](../world_http_test.go) kontrolliert den Weg von der Anfrage bis zur JSON-Antwort.

In den Rohdateien bedeutet `position=0`, dass die Ziel-ID unter den ersten zehn fehlt. `found=0` kennzeichnet eine leere Antwort. Das [Vergleichsskript](compare_search.py) bricht ab, sobald sich die Eingaben, die erwarteten Orte oder die Anzahl der Testfälle zwischen den Läufen unterscheiden. Die Stichprobe wurde beim Entwickeln der Gewichtung ausgewertet. Für eine unabhängige Bewertung wäre eine zusätzliche Auswahl echter Suchanfragen mit vorab festgelegten Zielorten besonders aussagekräftig.
