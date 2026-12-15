---
title: LB M321 - Verteilte Systeme programmieren
author: Straub Alexander
repository: https://github.com/Keinstein0/HomeserverCentral
---


*Notiz: Dies ist das unkorrigierte sourcedokument für die tatsächliche dokumentation. Für tatsächliche dokumentation bitte das .odt dokument anschauen*

# Handlungsziel 1:
## Theorie:

### Architekturen
Insgesamt gibt es einige unterschiedliche möglichkeiten softwaresysteme zu strukturieren:
// TODO: Convert into actual markdown table
System | Beschreibung | Vorteile | Nachteile | Anwendungsfall | (optional beispiel)
|---|---|---|---|---|---|
Monolith | Ein einzelner container/prozess/server führt alle aktionen durch | Einfach zu Bauen, Weniger komplexität im kleinen rahmen | Skaliert schlecht: Für mehr kapazität fast nur vertikal skalierbar, Für mehr Features chaotisch | Bei einem kleinen projekt dessen ziel es ist "einfach funktionieren" | n/a in diesem code
Client-Server | Viele clients verbinden sich auf wenige server und teilen so die totale last | Weniger serverauslastung nötig wenn clients teil übernehmen | Keine 100%ige kontrolle über die Clients | Web applikationen mit welchen die nutzer über GUIs interagieren, Online Games | Hier die Kombination aus Nginx (frontend) und dem MatrixAuthGateway wobei die Clients mit dem Server interagieren, um sich einzuloggen
SOA (mit ESB) | Ein verteiltes system indem mehrere verteilte prozesse über eine Standardisierte Kommunikationsstelle und Datenbank kommunizieren | Skaliert Horizontal, wiederverwendbare Services und zentrale Steuerung über den ESB, Modularer entwicklungsprozess | Komplexerer austasch zwischen komponenten als beim Monolith, Bottlenecks datenbank und Enterprise Service Bus | Komplexe aber tracebare (ACID) geschäftsanwendungen wie z.b in ERPs | Bankanwendungen, Versicherungen etc.
Microservices | Individuelle skalierbare services kommunizieren zwischeneinander wobei jeder service genau eine aufgabe erfüllt. Statt wie im SOA besitzt aber hier jeder service seine eigenen Datenbanken statt einem Zentralisierten flaschenhals | Modular und Skalierbar, Komponenten können einfach ausgewechselt und dupliziert werden, Jeder entwickler kann an einem Service nach seinen bevorzugten methoden arbeiten | Multilinguale Projekte, Overhead bei kleineren Projekten, Unübersichtlichere Abläufe | Moderne und Skalierbare Business Applikationen, Webapps | Architektur des gesamten Homeservers
P2P/Föderiertes System | Ein system in dem unterschiedliche entitäten ein gleiches stück software verfügen und sich dieses über ein standardisiertes protokoll austauschen. Hierbei wird zwischen P2P (Gleichberechtigte Clients ohne Server) und Federated (Gleichberechtigte Server) unterschieden | Vertrauenswürdiger da teile der software auf eigener infrastruktur laufen, Kein zentralisierter server, von dem alles abhängt | Komplexere sicherheit da alle "Peers" als gleich behandelt werden ohne zentralisierte verifikation | Hypermodulare zwischenorganisatorische programme | E-Mail, Matrix

#### Verteilte vs Zentralisierte Systeme verwenden
**Zentral**: Kein Netzwerk-Overhead zwischen Modulen, einfache ACID-Konsistenz, leichtes Debugging => aber Single Point of Failure und begrenzte (vertikale) Skalierung

**Verteilt**: Höhere Ausfallsicherheit, unabhängige Skalierung und Deployments => aber Netzwerklatenz, komplexere Konsistenz, (Bei föderierten Systemen und Client-Server: weniger vertrauen zwischen komponenten) und höheren Betriebsaufwand (Monitoring, Orchestrierung)

### Wichtige Wörter:
**Transactions**: Liste von Atomaren änderungen welche auf einmal ausgeführt werden kann um konflikte zwischen gleichzeitigen änderungen zu verhindern. SQL beispielsweise setzt dies mit dem `TRANSACTION` Query um. Wenn jedoch in einer Verteilten Architektur jeder Service seine eigene Datenbank hat, lässt sich dies nicht mehr umsetzen, also kommmen konzepte wie Eventual Consistency zum einsatz.

**CQRS**: (Command Query Responsibility Segregation) Pattern welches Read Operationen von Write Operationen aufteilt und so optimiert. Dadurch können Lese und Schreibmodelle unabhängig voneinander optimiert und skaliert werden.

**Event Sourcing**: Event Sourcing ist das konzept, dass man statt einen Fixen State (z.b Bankkonto 50.- -> Bankkonto 75.-) die Transakton notiert. Dies führt zwar zu einer höheren Datenmenge, erlaubt aber eine bessere Nachverfolgbarkeit und lässt sich sogar mit CQRS verbinden.

### Migration mit Strangler Pattern

Um von einer Architektur zu einer anderen zu migrieren (oft von einem Monolithen zu einer Microservice Architektur) kann man das Strangler pattern anwenden. Hierbei "stranguliert" man praktisch den alten Service indem man mehr und mehr seiner funktionalität auf microservices migriert. Ein Router (reverse proxy) sitzt vor den services und erlaubt so, dass aufgaben eine nach der anderen an dedizierte services weitergegeben werden können. Dies entlastet den monolithen über zeit und führt schneller zu konkreten resultaten als wenn man den ganzen Monolithen in einem schritt ersetzt. 

Die Migration von softwaresysthemen ist generell komplex, denn man will möglichst downtime minimieren und der beste moment um den monolithen auszuwechseln wäre bereits gestern gewesen. So kann es sein dass wenn der prozess zu lang geht dass die verwendeten technologien bis dahin wieder veraltet sind. Auch ist es kompliziert Daten Schrittweise zu migrieren, da diese daten so Redundant und womöglich desynchronisiert in 2 Datenbanken liegen könnten.


## Umsetzung in meinem Projekt:

Mein Projekt ist nach Microservices umgesetzt, da ich so einfach und modular vorgebaute services, wie matrix, hinzufügen und entfernen kann. Die architektur kann man so einsehen:

![Container- und Netzwerkarchitektur von HomeserverCentral](assets/architecture.svg)

Obwohl ich zwar schon von Begin an microservices verwendete musste ich tatsächlich eine Strangler Pattern mässige migration durchführen, als ich meine Custom Status API mit dem Standard Prometheus Container Ersetzte. 
![Git-Verlauf der Migration von der Status API zu Prometheus](assets/git-prometheus-migration.png)
Prometheus ersetzte die Status API komplett und so wurde auch aus diesem Caddy block:
```caddy
	handle_path /api/status/* {
		import matrix_gate "status-viewers"
		reverse_proxy status-api:5001
	}
```
Einer der auf prometheus referenzierte:
```caddy
	handle_path /api/status/* {
		import matrix_gate "status-viewers"
		reverse_proxy prometheus:9090
	}
```

## Reflektion

Das Migrieren zu Prometheus war alles in allem ein wenig stressig, denn während ich zwar noch keine Dependencies auf der Status API hatte musste ich trotzdem alle meine container auf die standard prometheus endpunkte anpassen. So musste ich auch für beispielsweise Tuwunel, meinen matrix server, einen sidecar aufsetzen der die Matrix internen logs für Prometheus übersetzt.

Allgemein bin ich aber sehr zufrieden mit dem wechsel auf prometheus im vergleich zur alten status API die nur up/down anzeigen konnte. Insbesondere einzusehen wie sehr mein server ausgelastet wird finde ich sehr spannend. Um genau zu sein fand ich es noch so spannend dass ich schlussendlich sogar explizit in meinen neusten containern (NATS, backup-worker, matrix-adapter) pakete implementierte die mir höchst detaillierte metriken zu diesen containern geben.
![Prometheus-Graph der Speichernutzung (process_resident_memory_bytes) pro Service](assets/prometheus-memory-metrics.png)


