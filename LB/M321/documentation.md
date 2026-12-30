---
title: LB M321 - Verteilte Systeme programmieren
author: Straub Alexander
repository: https://github.com/Keinstein0/HomeserverCentral
---


*Notiz: Dies ist das unkorrigierte Sourcedokument für die tatsächliche Dokumentation. Für die tatsächliche Dokumentation bitte das .odt-Dokument anschauen.*

# Handlungsziel 1
## Theorie

### Architekturen
Insgesamt gibt es einige unterschiedliche Möglichkeiten, Softwaresysteme zu strukturieren:

| System | Beschreibung | Vorteile | Nachteile | Anwendungsfall | Beispiel |
|---|---|---|---|---|---|
| Monolith | Ein einzelner Container/Prozess/Server führt alle Aktionen durch | Einfach zu bauen, weniger Komplexität im kleinen Rahmen | Skaliert schlecht: für mehr Kapazität fast nur vertikal skalierbar, bei mehr Features chaotisch | Bei einem kleinen Projekt, dessen Ziel es ist, "einfach zu funktionieren" | Airlines, Regierung, ERPs |
| Client-Server | Viele Clients verbinden sich mit wenigen Servern und teilen so die totale Last | Weniger Serverauslastung nötig, wenn Clients einen Teil übernehmen | Keine 100%ige Kontrolle über die Clients | Web-Applikationen, mit welchen die Nutzer über GUIs interagieren, Online-Games | Hier die Kombination aus Nginx (Frontend) und dem MatrixAuthGateway, wobei die Clients mit dem Server interagieren, um sich einzuloggen |
| SOA (mit ESB) | Ein verteiltes System, in dem mehrere verteilte Prozesse über eine standardisierte Kommunikationsstelle und Datenbank kommunizieren | Skaliert horizontal, wiederverwendbare Services und zentrale Steuerung über den ESB, modularer Entwicklungsprozess | Komplexerer Austausch zwischen Komponenten als beim Monolithen, Bottlenecks bei Datenbank und Enterprise Service Bus | Komplexe, aber nachvollziehbare (ACID) Geschäftsanwendungen wie z. B. in ERPs | Bankanwendungen, Versicherungen etc. |
| Microservices | Individuell skalierbare Services kommunizieren untereinander, wobei jeder Service genau eine Aufgabe erfüllt. Statt wie bei SOA besitzt hier aber jeder Service seine eigene Datenbank statt eines zentralisierten Flaschenhalses | Modular und skalierbar, Komponenten können einfach ausgewechselt und dupliziert werden, jeder Entwickler kann an einem Service nach seinen bevorzugten Methoden arbeiten | Multilinguale Projekte, Overhead bei kleineren Projekten, unübersichtlichere Abläufe | Moderne und skalierbare Business-Applikationen, Webapps | Architektur des gesamten Homeservers |
| P2P / Föderiertes System | Ein System, in dem unterschiedliche Entitäten über das gleiche Stück Software verfügen und sich über ein standardisiertes Protokoll austauschen. Hierbei wird zwischen P2P (gleichberechtigte Clients ohne Server) und Föderiert (gleichberechtigte Server) unterschieden | Vertrauenswürdiger, da Teile der Software auf eigener Infrastruktur laufen, kein zentralisierter Server, von dem alles abhängt | Komplexere Sicherheit, da alle "Peers" als gleich behandelt werden ohne zentralisierte Verifikation | Hypermodulare zwischenorganisatorische Programme | E-Mail, Matrix |

#### Verteilte vs. zentralisierte Systeme verwenden
**Zentral:** Kein Netzwerk-Overhead zwischen Modulen, einfache ACID-Konsistenz, leichtes Debugging => aber Single Point of Failure und begrenzte (vertikale) Skalierung.

**Verteilt:** Höhere Ausfallsicherheit, unabhängige Skalierung und Deployments => aber Netzwerklatenz, komplexere Konsistenz (bei föderierten Systemen und Client-Server auch weniger Vertrauen zwischen Komponenten) und höherer Betriebsaufwand (Monitoring, Orchestrierung).

### Wichtige Wörter
**Transactions:** Liste von atomaren Änderungen, welche auf einmal ausgeführt werden können, um Konflikte zwischen gleichzeitigen Änderungen zu verhindern. SQL beispielsweise setzt dies mit dem `TRANSACTION`-Query um. Wenn jedoch in einer verteilten Architektur jeder Service seine eigene Datenbank hat, lässt sich dies nicht mehr einfach umsetzen, also kommen Konzepte wie Eventual Consistency zum Einsatz.

**CQRS:** (Command Query Responsibility Segregation) Pattern, welches Read-Operationen von Write-Operationen aufteilt und so optimiert. Dadurch können Lese- und Schreibmodelle unabhängig voneinander optimiert und skaliert werden.

**Event Sourcing:** Event Sourcing ist das Konzept, dass man statt eines fixen States (z. B. Bankkonto 50.- -> Bankkonto 75.-) die Transaktion notiert. Dies führt zwar zu einer höheren Datenmenge, erlaubt aber eine bessere Nachverfolgbarkeit und lässt sich sogar mit CQRS verbinden.

### Migration mit Strangler Pattern

Um von einer Architektur zu einer anderen zu migrieren (oft von einem Monolithen zu einer Microservice-Architektur), kann man das Strangler Pattern anwenden. Hierbei "stranguliert" man praktisch den alten Service, indem man mehr und mehr seiner Funktionalität auf Microservices migriert. Ein Router (Reverse Proxy) sitzt vor den Services und erlaubt so, dass Aufgaben eine nach der anderen an dedizierte Services weitergegeben werden können. Dies entlastet den Monolithen über Zeit und führt schneller zu konkreten Resultaten, als wenn man den ganzen Monolithen in einem Schritt ersetzt.

Die Migration von Softwaresystemen ist generell komplex, denn man will Downtime möglichst minimieren, und der beste Moment, um den Monolithen auszuwechseln, wäre bereits gestern gewesen. So kann es sein, dass wenn der Prozess zu lange geht, die verwendeten Technologien bis dahin wieder veraltet sind. Auch ist es kompliziert, Daten schrittweise zu migrieren, da diese Daten so redundant und womöglich desynchronisiert in zwei Datenbanken liegen könnten.


## Umsetzung in meinem Projekt

Mein Projekt ist nach Microservices umgesetzt, da ich so einfach und modular vorgebaute Services wie Matrix hinzufügen und entfernen kann. Die Architektur kann man hier einsehen:

![Container- und Netzwerkarchitektur von HomeserverCentral](assets/architecture.svg)

Obwohl ich zwar schon von Beginn an Microservices verwendete, musste ich tatsächlich eine Strangler-Pattern-mässige Migration durchführen, als ich meine Custom Status API mit dem Standard-Prometheus-Container ersetzte.
![Git-Verlauf der Migration von der Status API zu Prometheus](assets/git-prometheus-migration.png)
Prometheus ersetzte die Status API komplett, und so wurde auch aus diesem Caddy-Block:
```caddy
	handle_path /api/status/* {
		import matrix_gate "status-viewers"
		reverse_proxy status-api:5001
	}
```
einer, der auf Prometheus referenzierte:
```caddy
	handle_path /api/status/* {
		import matrix_gate "status-viewers"
		reverse_proxy prometheus:9090
	}
```

## Reflexion

Das Migrieren zu Prometheus war alles in allem ein wenig stressig, denn während ich zwar noch keine Dependencies auf der Status API hatte, musste ich trotzdem alle meine Container auf die Standard-Prometheus-Endpunkte anpassen. So musste ich beispielsweise auch für Tuwunel, meinen Matrix-Server, einen Adapter in das MatrixAuthGateway einbauen, welcher den Status von Matrix für Prometheus übersetzt.

Allgemein bin ich aber sehr zufrieden mit dem Wechsel auf Prometheus im Vergleich zur alten Status API, die nur Up/Down anzeigen konnte. Insbesondere einzusehen, wie sehr mein Server ausgelastet wird, finde ich sehr spannend. Um genau zu sein, fand ich es noch so spannend, dass ich schlussendlich sogar explizit in meinen neusten Containern (NATS, backup-worker, matrix-adapter) Pakete bzw. Exporter implementierte, die mir höchst detaillierte Metriken zu diesen Containern geben.
![Prometheus-Graph der Speichernutzung (process_resident_memory_bytes) pro Service](assets/prometheus-memory-metrics.png)


# Handlungsziel 2
## Theorie

### Systemkomponentenkategorien

| Systemkomponentenkategorie | Anwendung | Beispiel |
|---|---|---|
| Reverse Proxy | Router => Welche Request geht an welchen Service? Verwendet, um Requests, die auf den Server kommen, an den passenden Service weiterzuleiten | Caddy, Nginx Proxy Manager |
| Message Broker | Asynchrone Entkopplung der Kommunikation zwischen Services, ideal für das Abfedern von Lastspitzen | RabbitMQ, NATS |
| Monitoring | Überwachung der Funktionstüchtigkeit der Komponenten, geeignet, wenn man ein Problem diagnostizieren muss | Prometheus |
| Auth/IAM | Authentifizierung und Autorisierung, oft direkt einbaubar in den Reverse Proxy; sollte man verwenden, wenn nicht jeder Zugriff auf alles haben soll | MatrixAuthGateway-Container |
| Storage/Cache | Lagerung und Austausch von Daten für Datenpersistenz | BackupWorker (verbindet zu Remote File Storage), Matrix (Message-Datenbank) |
| Service Discovery | Identifizierung der Services inklusive Skalierung | Docker |

### Message Queues

Wenn eine Request, etwas zu machen, nicht so hoch priorisiert ist wie HTTP, welches eine sofortige Antwort erwartet, kann man eine Message Queue verwenden. Im Gegensatz zu HTTP, welches synchron sofort eine Antwort will, agiert eine Message Queue als eine langsame Schlange von Events, die Services einen nach dem anderen nach dem Prinzip der Eventual Consistency abarbeiten können. Man kann sich dies wie eine Art Trello-Board vorstellen, auf dem es sogenannte "Pub(lisher)s" gibt, welche Events publizieren, und "Sub(scriber)s", die diese Events entgegennehmen und abarbeiten. Das Publizieren eines Events passiert praktisch nach Fire-and-Forget, also auch wenn der Zielservice gerade down ist, kann dieser das Event bearbeiten, sobald er wieder online kommt.

Dies macht es besonders nützlich für Hintergrundevents wie beispielsweise das Durchführen einer Zahlung. Das schnelle, synchrone Frontend kann hier eine Nachricht publizieren: "Hey alle Abonnenten von `payment.purchase`, Kunde X muss 15 CHF zahlen", und ein Abonnent dieses Events lädt es herunter, um es zu bearbeiten. Hierbei ist der Publisher vom Subscriber komplett getrennt, was Komponenten modularer und austauschbarer macht.

## Umsetzung in meinem Projekt

Wie bereits erklärt, kommen die meisten Komponenten in meinem Projekt zum Einsatz. Prometheus ist bei der Maintenance des Servers besonders nützlich, denn damit erhalte ich eine Übersicht über den Status meiner Services.
![Prometheus Target Health Übersicht mit allen 8 aktiven Services](assets/prometheus-targets.png)
Nicht nur kann ich wie in diesem Bild sehen, ob die Services aktuell laufen, sondern es erstellt auch eine Historie über Zeit. Prometheus fragt die `/metrics`-Endpunkte der jeweiligen Services periodisch ab und erkennt so Latenzen, Uptime sowie viele weitere interessante Metriken wie z. B. CPU-/RAM-Usage. Alle diese Informationen kann ich zentralisiert von diesem Server anzeigen. Des Weiteren kann ich Prometheus auch direkt über die API anfragen und mir so in meinem eigenen Frontend ein Dashboard zu meinem Serverstatus bauen.

Für meine Message Queue verwende ich NATS, denn NATS verwendet passiv weniger Ressourcen als grössere MQs wie RabbitMQ. Bei mir wird es verwendet, um im Hintergrund Backups durchzuführen. Hierbei publiziert NATS automatisch alle 24 h ein Event, welches den gesamten Backup-Prozess triggert. Hier die Konfiguration meiner Message Queue. JetStream ist hier das Tool, welches diese Events auf meiner SSD sicher speichert:
```conf
server_name: "homeserver-nats"
port: 4222

# Internal HTTP monitoring endpoint (/healthz, /varz, /jsz, /connz).
# Never published to the host in production.
http_port: 8222

jetstream {
  store_dir: "/data"
  max_memory_store: 128M
  max_file_store: 1G
}
```

## Reflexion
Die Entwicklung an diesem Projekt war schon immer ein wenig ärgerlich. Glücklicherweise konnte ich das DevOps-Modul dazu verwenden, dieses Projekt vernünftig aufzusetzen, aber es brauchte dennoch sehr viel Zeit und Aufwand. So musste ich für die Entwicklung dieses Tools in meinem DevContainer wiederum Docker installieren, um die Container testen zu können. Ausserdem musste ich externe Services wie Tuwunel mit einem Mock im Dev- und Testsetup widerspiegeln. Hier half mir insbesondere das automatisierte Testsetup, denn so konnte ich in einem kontrollierten, immer gleichen Environment testen, ob noch alles sauber miteinander interagiert. Ich musste auch das Caddyfile so konfigurieren, dass es für beides (mein Prod- und Dev-Environment) funktionierte. So musste ich beispielsweise `AUTO_HTTPS=off` definieren, sodass es nicht versuchte, für meinen Localhost ein Zertifikat zu bestellen.

Ich musste auch zwei komplett separate `docker-compose`-Dateien erstellen, denn das Test-Compose involvierte noch weitaus mehr Komponenten, welche ich für den Austausch zwischen den einzelnen Komponenten brauchte.

Trotzdem bin ich recht froh, dass ich keinen Monolithen gebaut habe, denn so kann ich fertige Komponenten direkt aus dem Internet holen und sie sauber mit meinem Setup interagieren lassen. Für ein eventuelles kleineres Projekt würde sich so ein Entwicklungschaos aber nicht lohnen. Für die Zukunft weiss ich jetzt, dass ich mein Testsetup von Anfang an von meinem Prodsetup trennen muss, eventuell sogar jede Komponente alleine entwickeln, anhand von Mocks testen und erst im absolut finalen Schritt alles zusammenbringen.

# Handlungsziel 3
## Theorie

### Schnittstellen
Generell gibt es zwei Arten von möglichen Schnittstellen: synchrone und asynchrone.

#### Synchrone Schnittstellen
Synchrone Schnittstellen wie HTTP verhalten sich funktional wie ein Anruf: Person A ruft Person B an und beide sind während des Informationsaustauschs komplett beschäftigt. Es wird entweder mit einer sofortigen Antwort oder einer sofortigen Fehlermeldung gerechnet. Dies ist nützlich bei vordergründigen Aufgaben wie dem Serven eines Frontends, wobei der Nutzer entweder sofort die Seite oder sofort einen Error sehen will.

#### Asynchrone Schnittstellen
Asynchrone Schnittstellen wie Message Queues verhalten sich eher wie ein E-Mail: Person A sendet (publiziert) ein E-Mail an Person B. Hierbei erwartet Person A keine sofortige Antwort und kann weiterarbeiten. Person B abonniert (subscribed) hierbei diesen "Nachrichtenfeed" und kann die Nachricht bearbeiten, sobald sie jeweils Zeit hat. Dies ist besonders nützlich für Hintergrundaufgaben wie das Durchführen von Backups oder die Synchronisation zwischen Datenbanken.

Eine solche Trennung wird generell als das "Pub-Sub"-Pattern bezeichnet. Dieses Pattern hat den Vorteil, dass Sender und Empfänger nicht gekoppelt sind, was erlaubt, Services nicht nur auszutauschen, sondern auch auf mehrere "Workers" aufzuteilen (Fan-out).


### Schwierigkeiten
Bei dem Austausch zwischen Services können einige Probleme vorkommen, insbesondere da so viele unterschiedliche, individuelle Komponenten vorhanden sind. Ein Beispiel wäre der Fall, dass ein Service down ist. Darauf müssten alle anderen Container, die mit diesem interagieren, reagieren. Hier kann man mit Retries und Timeouts arbeiten, um zu verhindern, dass andere Container auch kaputtgehen. Weitere Probleme können Pfadkollisionen sein, denn jeder Service muss einen einzigartigen Pfad vom Reverse Proxy erhalten. Ist dies nicht der Fall, kann es zu Konflikten zwischen Ressourcen führen. Auch können Schemas über die Zeit migrieren, z. B. wenn ein neuer Parameter zu einem MQ-Event hinzugefügt wird, was die Kompatibilität zwischen Komponenten aufheben kann. Ein weiteres mögliches Problem ist auch die Idempotenz bei Anfragen, also dass eine doppelte Anfrage (z. B. aufgrund eines der obigen Fehler) nicht doppelt ungewollte Effekte auslöst. Beispielsweise, dass eine Zahlung mehrfach bearbeitet würde.

### Authentication und Authorization
In einem verteilten System muss man Authentifikation (Wer greift zu?) und Autorisierung (Was darf diese Person machen?) sicher implementieren. Ohne diese Mechanismen könnte jeder Internet-Client auf alle Services zugreifen und diese zu schadhaften Zwecken verwenden. Insbesondere da das System verteilt ist, macht es nur wenig Sinn, jeden Service individuell sein Auth handeln zu lassen, und es führt zu viel unnötigem Programmieraufwand. Daher macht es Sinn, diese Aufgaben einem zentralisierten Service zu übergeben und diesen direkt in den Reverse Proxy zu integrieren. Hierbei übernimmt der Service die Rolle der Authentication, indem er anhand einer Logik (bspw. Benutzername + Passwort) die Identität des Nutzers erkennt und validiert. Dieser Service übernimmt des Weiteren auch die Autorisierung, indem er validiert, ob ein Nutzer einen Service verwenden darf. Dieser Service wird dann vom Reverse Proxy verwendet, um diese Zugriffsregeln durchzusetzen.


## Umsetzung in meinem Projekt
### Backup-Workflow mit NATS
Im Projekt verwende ich hauptsächlich synchrone Schnittstellen wie HTTP für sofortige, synchrone Antworten auf Anfragen. Einige Prozesse, die jedoch nicht mit Priorität "Sofort" laufen müssen (wie beispielsweise der Backupzyklus meiner Services), laufen über NATS. Hierbei läuft der Backup-Prozess wie folgt ab:

![Sequenzdiagramm der nächtlichen Backup-Choreographie über NATS JetStream](assets/backup-sequence.svg)

*(Schlägt ein Schritt fehl, publizieren `matrix-adapter` oder `backup-worker` eine Fehlermeldung auf `notify.backup`, und JetStream wiederholt die Zustellung gemäss Consumer-Backoff.)*

Da das Senden einer Bestätigungsnachricht sowie das Durchführen eines Backups Hintergrundaufgaben sind, laufen diese über NATS. Dass dies funktioniert, sieht man in meinem persönlichen Chat mit dem Bot:
![Matrix-DM-Verlauf mit ops-bot: Initiale Fehler-Retries und erfolgreiche tägliche Backups](assets/matrix-backup-dm.png)

### AuthN + AuthZ mit Caddy
In meiner Architektur validiert ein dedizierter Service Nutzer mit der Nutzerdatenbank der Matrix-Chatapp. Für AuthN wird die Identität des Nutzers gegenüber Matrix authentifiziert, und anhand eines Gruppenchats, welcher einen Service repräsentiert, wird dann AuthZ für einen Service geregelt. In Caddy sieht ein gesicherter Block also so aus:

```caddy
# -------------------------------------------------------------
# Status Subdomain (Prometheus)
# -------------------------------------------------------------
# Prometheus is gated behind room membership so unauthorized visitors
# cannot inspect infrastructure metrics. The relative matrix_gate redirect
# (see the snippet above) requires /login.html and /auth-assets/* to be
# served on this host too (under /auth-assets/* so they never collide with
# Prometheus's own /assets/* UI bundle).
{$STATUS_SITE:status.keinstein0.ch} {
	# Static auth pages + shared auth assets are served by the homepage
	# container (micro-frontend architecture, CONTINUOUS_DEPLOYMENT.md §2).
	# The nginx inside preserves error statuses (e.g. /403.html -> 403), so
	# the handle_errors block below keeps returning true 403s through the
	# proxy hop.
	import auth_routes

	# Protected Prometheus UI/API - only members of the "status-viewers" room.
	# On 401 the snippet redirects to /login.html?redirect=...&room=status-viewers;
	# on 403 it serves /403.html; on 200 the request falls through to the proxy.
	handle {
		import matrix_gate "status-viewers"
		reverse_proxy prometheus:9090
	}

	# Error pages: only 401/403/404 have static pages in the Homepage bundle.
	# Other codes (405, 502, ...) must NOT be rewritten to /{code}.html — the
	# proxy hop would hit the SPA-less file_server and return 200 with
	# index.html, masking the real error. `respond` preserves the true status.
	handle_errors {
		@known_error `{err.status_code} == 401 || {err.status_code} == 403 || {err.status_code} == 404`
		handle @known_error {
			rewrite * /{err.status_code}.html
			reverse_proxy homepage:80
		}
		respond "Error {err.status_code}" {err.status_code}
	}
}
```

## Reflexion
Bei den Schnittstellen hatte ich alles in allem nur wenige *technische* Probleme. Einzig hatte ich einen ärgerlichen Bug mit einem Pfadkonflikt, der zwischen Prometheus' `/assets` und dem `/assets` meines Auth-Service auftauchte. Da das Frontend des Auth-Service bei jedem anderen Service mitgesendet wird, führte dies zu einem Konflikt. Lösen konnte ich es aber recht einfach, indem ich den Assets-Ordner vom Auth-Gateway in `/auth-assets` umbenannte.

Das Hauptproblem hier lag dabei, als ich mir überlegen musste, wo ich die asynchronen Schnittstellen einbringen wollte. Die restlichen Teile der LB waren bereits schnell geplant, einzig für die Idee mit dem Backup-Prozess brauchte es eine Weile. Hier versuchte ich zusammen mit KI einen guten Anwendungsbereich zu etablieren, welcher mir auch praktischen Nutzen bringen würde. Andere Ideen (wie ein Game nur für diese LB oder **nur** der Notification-Service) empfand ich als nicht besonders nützlich für meine Zwecke. Aufgrund dieser Ideenlosigkeit verzögerte ich mein Projekt auch recht viel, bis ich schliesslich bei einem Bekannten dessen Backup-Kette sah und mir auffiel, dass ich überhaupt gar keine Backups hatte und dass dies vielleicht eine mögliche Integration wäre. Von diesem Punkt an konnte ich zusammen mit meinem neuen LLM-Harness (Google Antigravity in VSC statt vorher Cherry Studio) schnell eine Spezifikation aufbringen und umsetzen.



# Handlungsziel 4
## Theorie
### Container + Virtualisierung
Beim Arbeiten mit Microservices ist es wichtig, dass man diese Services überhaupt isolieren kann. Dort kommt die Virtualisierung mit Docker ins Spiel. So laufen auf meinem Homeserver beispielsweise einige Services in unterschiedlichsten Sprachen:
 - Das Auth-Backend läuft in Python
 - Die Proxies und Worker verwenden Go
 - Die Homepage basiert auf zu HTML/CSS/JS kompiliertem Svelte-Code, geservt von Nginx

Dass alle diese Umgebungen auf meinem Server isoliert laufen können, braucht es *Virtualisierung*. Das heisst, dass Prozesse isoliert werden, aber trotzdem mit einer Abstraktion der darunterliegenden Betriebssystemfunktionen interagieren können. Für diese Isolation gibt es zwei praktische Wege:
- **Virtual Machines** sind ein Stück Software, welches wiederum ein vollständiges Betriebssystem für einen Prozess bereitstellt.
- **Container** sind die neuere Alternative: In diesen werden nur die minimal nötigen Funktionen eingepackt, was sie für kleinere Prozesse effizienter macht.

Bei Microservices konkret, wie auch auf meinem Homeserver, machen Container mehr Sinn. Abgesehen von der kleineren Grösse und dem geringeren Overhead für minimale Prozesse gibt es noch einige weitere Vorteile:
 - **Modularität:** Container können als fixfertiges Paket importiert und verwendet werden. Statt nötige Runtimes für Sprachen zu installieren, kann man einfach `docker compose up -d` ausführen und es läuft.
 - **Sicherheit:** Da Container isoliert laufen und individuell keinen Root-Access haben, erschwert es das Übernehmen der Host-Maschine *(macht dies aber nicht unmöglich)*.

### Skalierung
Generell gibt es zwei Arten von Skalierung:

#### Vertikale Skalierung
Braucht ein Prozess mehr Ressourcen, werden diese alleine von der Host-Maschine bereitgestellt. Braucht also eine Datenbank beispielsweise mehr Speicherplatz, muss die Host-Maschine aufgerüstet werden. Dies ist zwar technisch simpler umzusetzen, jedoch steigen mit dieser Methode die Skalierungskosten exponentiell. Ein Computer mit einer 512 GB SSD lässt sich noch einfach auftreiben im Vergleich zu einem solchen mit 2 TB, 8 TB oder 128 TB.

#### Horizontale Skalierung
Braucht in der horizontalen Skalierung ein Prozess mehr Leistung, wird der Prozess selber über mehrere Host-Maschinen aufgeteilt. Braucht also eine Datenbank mehr Speicherplatz, kann eine zweite Maschine angeschafft werden und die Anfragen werden zwischen den beiden Servern aufgeteilt. Dies ist jedoch technisch anspruchsvoller, denn Anfragen müssen zustandslos laufen. Der Vorteil bei dieser Lösung ist aber, dass die Kosten nur linear steigen: Braucht der Server 8 TB Speicher, lässt sich der Traffic auf 16 "Nodes" mit jeweils 512 GB SSD aufteilen.

### Dokumentation & OpenAPI
Insbesondere in verteilten Systemen ist Dokumentation kritisch. Da die jeweiligen Services über Schnittstellen-Verträge kommunizieren, ist es wichtig, dass diese Schnittstellen-Verträge klar und aktuell dokumentiert sind.

Hierbei kommt OpenAPI ins Spiel, denn es ist ein maschinenlesbares Format für genau diese Schnittstellen-Verträge. OpenAPI zu verwenden bringt jedoch noch weitere Vorteile als einfache Dokumentation, denn als Standard gibt es einige Tools (wie z. B. Swagger), die einem erlauben, automatisierte sowie manuelle Tests einfach durchzuführen.

### Überprüfung & Fehlerbehebung
Im Vergleich zu zentralisierten, monolithischen Systemen ist das Debuggen von verteilten Systemen jedoch um einiges komplizierter. So hat man beispielsweise keinen eindeutigen Stacktrace, keine zentralisierten Logs oder sogar stille Fehler, sodass man Fehlverhalten gar nicht erst erkennt.

Wie auch bei jeder anderen Software ist die Sicherstellung der Funktionstüchtigkeit auch bei Microservices zentral. So lassen sich die einzelnen technischen Komponenten wie auch in den vorherigen Modulen über die bekannten Unit-Tests testen. Was jedoch insbesondere bei verteilten Systemen sehr hilfreich sein kann, ist das Testen der fertigen Komponenten selber mit Integrationstests. So kann man die Einhaltung der Schnittstellen-Verträge garantieren.

Abgesehen von einer Analyse des Codes ist es jedoch auch hilfreich, das tatsächlich laufende System zu überprüfen. Der Code kann noch so hochwertig sein, wenn gewisse Entitäten die Stromversorgung des Staubsaugers über diejenige des Homeservers priorisieren. Hier kann mit Monitoring (z. B. Prometheus), Healthchecks (Docker `/healthz`) und Logging (Loki) nachgeholfen werden. Diese Tools erlauben die Überprüfung der Funktionstüchtigkeit von Systemen, die im Betrieb sind.

Wie ich in meinem Projekt zum Schluss erkannte, haben automatisierte Tests zwar einige Vorteile wie Geschwindigkeit, Reproduzierbarkeit und mehr Simplizität, da man keinen komplizierten Teststack von Hand bedienen muss, um Regressionen über 8 Container hinweg zu tracken. Allerdings haben sie auch einige Probleme, denn man kann primär nur für Probleme testen, an die man denkt, und langzeitige Probleme festzustellen ist ebenfalls schwierig. Daher macht es Sinn, sich nicht nur auf eine der beiden Methoden zu fokussieren und neben automatisiertem Testing und Monitoring auch Nutzerfeedback (z. B. zu UI/UX und Edge Cases/Bug Reports) zu verwenden und auch manuell aufmerksam Probleme zu identifizieren.

## Umsetzung in meinem Projekt
### Docker auf meinem Server
Wie im Bereich Container bereits erwähnt, verwendet mein Homeserver einige Docker-Container, die isoliert voneinander arbeiten. So kann ich mein multilinguales Homeserver-Projekt in standardisierte, minimale Container verpacken.

Das hier ist der Container des Backup-Workers. Wie man anhand des Multi-Stage-Dockerfiles sieht, werden nur die minimal nötigen Abhängigkeiten mitgepackt, um einen leichten Container zu gewährleisten.

```dockerfile
# syntax=docker/dockerfile:1

# =============================================================================
# Builder stage - compile a statically linked, CGO-disabled Go binary.
# =============================================================================
FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux \
    go build -trimpath -ldflags="-s -w" -o /out/backupworker ./cmd/backupworker

# =============================================================================
# Runtime stage - minimal Alpine image with restic + ca-certificates (non-root).
# =============================================================================
FROM alpine:3

RUN apk add --no-cache ca-certificates restic tzdata && \
    addgroup -S app && adduser -S -G app app && \
    mkdir -p /cache/restic /restic-repo && \
    chown -R app:app /cache /restic-repo

COPY --from=builder /out/backupworker /usr/local/bin/backupworker

ENV RESTIC_CACHE_DIR=/cache/restic

USER app
EXPOSE 5003

ENTRYPOINT ["backupworker"]
```

### Skalierung
Da mein Homeserver generell recht minimal ist, entschied ich mich dafür, die Skalierbarkeit nicht aktiv zu prioritisieren. Während die Go-Container alle stateless sind und skalierbar wären, verwendet das Matrix Auth Gateway (in Python) eine In-Memory-Map `SESSIONS: dict[str, dict] = {}`, die ohne Weiteres nicht zwischen mehreren Instanzen geteilt werden könnte. Wollte ich meinen Homeserver jedoch wirklich skalieren, müsste ich diesen Mechanismus mit einer stateless Validation (z. B. JWT) ersetzen oder die Sessions zwischen Containern mit beispielsweise Redis teilen.

```python
# In-memory server-side session + membership caches.
# Fine for a single-instance homelab deployment; lost on restart (users
# just log in again). Swap for Redis if you ever run >1 replica.
SESSIONS: dict[str, dict] = {}
MEMBERSHIP_CACHE: dict[tuple[str, str], tuple[float, bool, int]] = {}

[...]


# Create session on successfull login attempt
# Returns cookie and appends matching session to internal map on success
# Redirects to unauthorized screen if not authorized
@app.route("/login", methods=["POST"])
def login_post():
	[...]

    SESSIONS[session_id] = {
        "user_id": canonical_user_id,
        "access_token": access_token,
        "created_at": time.time(),
    }
    log.info("Login OK for %s", canonical_user_id)

	[...]

    resp.set_cookie(
        COOKIE_NAME,
        signed,
        max_age=SESSION_MAX_AGE,
        httponly=True,
        secure=True,
        samesite="Lax",
        domain=COOKIE_DOMAIN,
    )
    return resp
```

### Dokumentation
#### Markdown-Dokumentationen
Auch beim Dokumentieren war KI sehr hilfreich beteiligt. So konnte ich damit veraltete Dokumentationen schnell (und mit schönen Grafiken) auf den neusten Stand bringen. So enthält auch mein `AGENTS.md` diese Klausel:
```markdown
## 2. Debt & Stale-Doc Radar

While reading code, configs, or docs, actively watch for:
- Outdated or untrustworthy documentation that contradicts the actual code
- Chaotic interactions, tight coupling, or fragile workarounds between services/containers
- Unclean placeholders, dead config, or unused code

**Behavior when spotted:**
- **Never derail** the current task to fix unrelated debt immediately.
- **Notify** me briefly in chat (e.g., `Debt spotted: ...`).
- **Log it directly** as a concise dated checkbox item in **Section 4** below (allowed even during fast/read-only sessions so I can approve the log entry in the editor and keep a clean trail for later cleanup passes).
- **Do not blindly trust** any file listed under Section 4 — verify against the actual code first.
- Clear resolved items from Section 4 when we run a cleanup pass.
```

#### Entwicklung gegen eine Spezifikation
Matrix ist kein einzelnes Programm, sondern eine Spezifikation zum Austausch von Nachrichten. Daher gibt es eine offizielle Spezifikation mit allen Endpunkten und wie sie auszusehen haben, die die jeweiligen Server und Clients zu implementieren haben. Diese werden auch von meinen "Pseudo-Clients" wie dem Matrix Auth Gateway oder dem Notifier eingehalten. Diese implementieren alle gegen die bestehende *Matrix Client-Server API v3*-Spezifikation. Beispiele von Endpunkten wären z. B. `POST /_matrix/client/v3/login` oder `GET /_matrix/client/v3/rooms/{roomId}/joined_members`.

Des Weiteren wurde auch ein Grossteil des Codes in diesem Projekt gegen eine Spezifikation von KI-Modellen implementiert. Ein Beispiel hierfür wäre das Dokument `TESTING.md`, welches als Spezifikation für die Funktionsweise der Tests diente.
![Git-Verlauf der Spec-Driven-Implementierung anhand von TESTING.md](assets/git-testing-spec.png)

### Fehlerbehebung
Die Fehlerbehebung in diesem Projekt war auch sehr *interessant*, denn zwar hatte ich bereits vom vorherigen Modul die automatisierte CI/CD, die mir nach wie vor meinen Code überprüft (was mich bereits auch mehrfach rettete):
![GitHub-Actions-CI-Durchläufe mit erkannten Fehlern und anschliessenden Fixes](assets/github-actions-ci.png)

Aber hatte ich nach wie vor einige Probleme, die ich mit einfachen Unit-Tests nicht hätte voraussehen können. Beispielsweise lernte ich soeben, als ich nach Weihnachten dieses Dokument schreiben wollte, dass nach nur schon 7 täglichen Backups mein Prozess scheinbar gecrasht war oder ähnlich.
![Matrix-Chat mit ops-bot: Ausfall der Backups zwischen dem 24. und 30. Dezember sowie erfolgreicher Lauf nach dem Fix](assets/matrix-backup-gap.png)
*Referenzpunkt: Heute, an dem Tag, an dem ich hier schreibe, ist der 30. Dezember; wie man sieht, läuft es seit dem Fix gestern wieder.*

Als ich jedoch auf Prometheus den Status des Containers checkte, sah es so aus, als wäre dieser nach wie vor online.
![Prometheus-Graph: backup-worker durchgehend online (up = 1) trotz ausgebliebener Backups](assets/prometheus-backup-worker-up.png)

Was könnte hier nur passiert sein? Da ich keine Error-Nachricht bekommen hatte und auch dieser Service lief, konnte ich den Fehler auf NATS eingrenzen. Also validierte ich mit dem Query `jetstream_stream_total_messages{stream_name="BACKUPS"}`, ob es das geschedulte Event noch gab, welches alle 24 h die Backup-Choreographie ausführen sollte, und:

![Prometheus-Abfrage ohne Daten für das abgelaufene NATS-Schedule-Event](assets/prometheus-empty-query.png)

Wie sich herausstellte, war eine Konfiguration dafür verantwortlich, die Events maximal 7 Tage zu leben gab, was das wiederholte Event nach 7 Tagen ablaufen liess.
![Git-Commit des 7-Tage-Backup-Bugfixes mit allen angepassten Dateien](assets/git-backup-bugfix.png)

## Reflexion
Zum Schluss fand ich es sehr spannend, auf einem grösseren Projekt mit einigem authentischem Spec Drift arbeiten zu können für dieses Modul. So tauschte ich nämlich die veraltete Status API mit Prometheus aus, was direkt 5 Dokumentationen veralten liess. Ich fand es auch angenehm, dass ich diese Dokumentationen schliesslich mithilfe eines KI-Agenten updaten konnte, statt diese manuell pflegen zu müssen.

Leider durfte ich, wie bereits im Fehlerbehebungsteil beschrieben, dann auch herausfinden, dass die automatisierten Tests doch nicht immer alles aufhalten. Realistisch wäre es nicht, dies bereits in der CI zu fangen, jedoch wäre es hier ganz klar nützlich, Alerts zu bekommen, falls ein solches Problem auftritt. Anderweitig verzichtete ich nämlich bewusst auf Alerts mit dem Hintergedanken, dass das Hauptproblem bei der Verfügbarkeit meines Servers bisher war, dass dieser ausgesteckt wurde, was auch den Prozess, der mir eine Nachricht hätte senden sollen, heruntergenommen hätte.

# Allgemeine Reflexion
Am Schluss fand ich die Arbeit am Projekt relativ erfolgreich. Es half sicher auch, dass ich bereits ein Projekt hatte, auf dem ich aufbauen konnte. Trotzdem, oder vielleicht genau deswegen, hatte ich jedoch einige Probleme damit, einen passenden Inhalt zu finden, der sich für dieses Modul eignete. Erst mit der Backup-Idee konnte ich richtig loslegen.

Auch lief der generelle Umgang mit KI in diesem Modul ein gutes Stück lockerer. Der Wechsel vom selbstgebastelten Cherry Studio mit schwächeren Modellen wie GLM 5.2 zu Gemini machte den ganzen Workflow recht viel einfacher. Ich konnte auch mit Spec-Driven Development experimentieren, was mir eine saubere Balance zwischen Funktionsverständnis und Effizienz gab.

Um ehrlich zu sein, wäre es gut möglich gewesen, den Homeserver als einen Monolithen aufzubauen, und vielleicht sogar besser, denn ich hätte so den Footprint von mehreren Runtimes drastisch kürzen können. Trotzdem finde ich die Entscheidung, Microservices zu verwenden, immer noch sinnvoll, denn so kann ich modular Komponenten hinzufügen und entfernen.

In der nahen Zukunft werde ich meinen Homeserver mit einem zweiten Raspberry Pi erweitern, und da ist es mit Microservices sehr viel einfacher, die Prozesse auf zwei Hosts aufzuteilen, als bei einem Monolithen. Zudem habe ich auch gelernt, dass ich evtl. doch externe Alerts brauche. Evtl. nicht für Server-Downtime, sondern für ebensolche Probleme wie fehlende Backups.
