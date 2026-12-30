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
System | Beschreibung | Vorteile | Nachteile | Anwendungsfall | (optional beispiel)
|---|---|---|---|---|---|
Monolith | Ein einzelner container/prozess/server führt alle aktionen durch | Einfach zu Bauen, Weniger komplexität im kleinen rahmen | Skaliert schlecht: Für mehr kapazität fast nur vertikal skalierbar, Für mehr Features chaotisch | Bei einem kleinen projekt dessen ziel es ist "einfach funktionieren" | Airlines, Regierung, ERPs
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

Das Migrieren zu Prometheus war alles in allem ein wenig stressig, denn während ich zwar noch keine Dependencies auf der Status API hatte musste ich trotzdem alle meine container auf die standard prometheus endpunkte anpassen. So musste ich auch für beispielsweise Tuwunel, meinen matrix server, einen adapter in das MatrixAuthGatway einbauen welches den Status von matrix in prometheus übersetzt.

Allgemein bin ich aber sehr zufrieden mit dem wechsel auf prometheus im vergleich zur alten status API die nur up/down anzeigen konnte. Insbesondere einzusehen wie sehr mein server ausgelastet wird finde ich sehr spannend. Um genau zu sein fand ich es noch so spannend dass ich schlussendlich sogar explizit in meinen neusten containern (NATS, backup-worker, matrix-adapter) pakete implementierte die mir höchst detaillierte metriken zu diesen containern geben.
![Prometheus-Graph der Speichernutzung (process_resident_memory_bytes) pro Service](assets/prometheus-memory-metrics.png)


# Handlungsziel 2:
## Theorie

### Systemkomponentenkathegorien
Softwarekathegorie | Anwendung | Beispiel
|---|---|---|
Reverse Proxy | Router => Welche request geht an welchen service? Verwendet um requests die auf den server kommen an den passenden service weiterzuleiten | Caddy, Nginx Proxy Manager
Message Broker | Asynchrone entkopplung der kommunikation zwischen services, ideal für das abfedern von Lastspitzen | RabbitMQ, NATS
Monitoring | Überwachung der Funktionstüchtigkeit der Komponenten, geeignet wenn man ein problem diagnostizieren muss | Prometheus
Auth/IAM | Authentifizierung und Autorisierung, oft direkt einbaubar in Reverse Proxy, sollte man verwenden wenn nicht jeder zugriff auf alles haben sollte | MatrixAuthGatway container
Storage/Cache | Lagerung und austausch von Daten für datenpersistenz | BackupWorker (verbindet zu remote file storage), Matrix (message datenbank)
Service Discovery | Identifizierung der Services inklusive mit skalierung | Docker

### Message Queues

Wenn eine Request etwas zu machen nicht so hoch prioritisiert ist wie HTTP, welches eine sofortige antwort erwartet. Kann man eine Message Queue verwenden. Im gegensatz zu HTTP, welches synchron sofort eine antwort will, agiert eine message queue als eine langsame schlange von events die services einen nach dem anderen nach dem Prinzip der Enventual Consistency abarbeiten können. Man kann sich dies wie eine art Trello Board vorstellen auf dem es sogenante "Pub(lisher)s" gibt, welche events Publizieren und "Sub(scriber)s" die diese events entgegennehmen und abarbeiten. Das Publizieren eines Events passiert praktisch nach fire and forget, also auch wenn der Zielservice gerade down ist kann dieser das Event bearbeiten sobald er wieder online kommt. 

Dies macht es besonders nützlich für hintergrundevents wie beispielsweise das Durchführen einer Zahlung. Das schnelle synchone frontend kann hier eine nachricht publizieren "Hey alle abbonenten von payment.purchase, kunde X muss 15CHF zahlen" und ein abbonent dieses events lädt es herunter um es zu bearbeiten. Hierbei ist der publikator vom subscriber komplett getrennt, was komponenten modularer und austauschbarer macht.

## Umsetzung in meinem Projekt

Wie bereits erklärt kommen die meisten Komponenten in meinem Projekt zum einsatz. Prometheus ist bei der Maintenance des servers besonders nützlich, denn damit erhalte ich eine übersicht über den status meiner services.
![Prometheus Target Health Übersicht mit allen 8 aktiven Services](assets/prometheus-targets.png)
Nicht nur kann ich wie in diesem Bild sehen ob die services aktuell laufen, sondern es erstellt auch eine historie über zeit. Prometheus fragt die /metrics endpunkte der jeweiligen services periodisch ab und erkennt so latenzen, uptime sowie viele weitere interessante metriken wie z.b CPU/RAM usage. Alle diese informationen kann ich zentralisiert von diesem server anzeigen. Des weiteren kann ich prometheus auch direkt über die API anfragen und mir so in meinem eigenen frontend ein dashboard zu meinem server status bauen.


Für meine message Queue verwende ich NATS denn NATS verwendet passiv weniger ressourcen als grössere MQs wie RabbitMQ. Bei mir wird es verwended um im hintergrund backups durchzuführen. Hierbei publiziert NATS automatisch alle 24h ein event welches den gesamten backup prozess triggert. Hier die Konfiguration meiner message Queue. Jetstream ist hier das tool welches diese events auf meiner SSD sicher speichert:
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
Die entwicklung an diesem Projekt war schon immer ein wenig ärgerlich. Glücklicherweise konnte ich das DevOps modul dazu verwenden dieses Projekt vernünftig aufzusetzen aber es brauchte dennoch sehr viel zeit und aufwand. So musste ich für die entwicklung dieses tools in meinem devcontainer wiederrum docker installieren um die container testen zu können. Ausserdem musste ich externe services wie tuwunel mit einem mock im dev und testsetup wiederspiegeln. Hier half mir insbesondere das automatisierte testsetup, denn so konnte ich in einem kontrollierten, immergleichen, environment testen ob noch alles sauber miteinander interagiert. Ich musste auch das Caddyfile so konfigurieren dass es für beides: mein Prod und Dev environment funktionierte. So musste ich beispielsweise `AUTO_HTTPS=off` definieren so dass es nicht versuchte für meinen localhost ein zertifikat zu bestellen.

Ich musste auch 2 komplett separate docker-composes erstellen, den das test-compose involvierte noch weitaus mehr komponenten welche ich brauchte für den austausch zwischen irgendwelchen komponenten. 

Trotzdem bin ich recht froh dass ich keinen Monolithen gebaut habe, denn so kann ich fertige komponenten direkt vom internet holen und sie sauber mit meinem setup interagieren lassen. Für ein eventuelles kleineres projekt jedoch würde sich so ein entwicklungschaos aber nicht lohnen. Für die zukunft weis ich jetzt aber dass ich mein Testsetup von anfang an von meinem Prodsetup trennen muss, eventuell sogar jede komponente alleine entwickeln und anhand mocks testen und erst im absolut finalen schritt diese erst zusammenbringen.

# Handlungsziel 3:
## Theorie

### Schnittstellen
Generell gibt es 2 arten von möglichen Schnittstellen: Synchrone und Asynchrone:

#### Synchrone Schnittstellen
Synchrone Schnittstellen wie http verhalten sich funktional wie ein Anruf: Person A ruft Person B an und beide sind wärend dem informationsaustausch komplett beschäftigt. Es wird entweder mit einer sofortigen antwort oder einer sofortigen fehlermeldung gerechnet. Dies ist nützlich bei vordergründigen aufgaben wie das serven eines Frontends, wobei der nutzer entweder sofort die seite oder sofort einen error sehen will.

#### Asynchrone Schnittstellen
Asynchrone Schnittstellen wie Message Queues verhalten sich eher wie ein E-Mail: Person A sended (Publiziert) ein E-Mail an Person B. Hierbei erwartet person A nicht eine sofortige Antwort und kann weiterarbeiten. Person B abboniert (Subscribed) hierbei zu diesem "Nachrichtenfeed" und kann die nachricht bearbeiten sobald sie jeweils zeit hat. Dies ist besonders nützlich für hintergrundaufgaben wie das durchführen von backups oder die Synchronisation zwischen Datenbanken

Eine solche trennung wird generell als das "sub/pub" pattern bezeichnet. Dieses pattern hat den vorteil dass so sender und empfänger nicht gekoppelt sind was erlaubt services nicht nur auszutauschen sondern auch auf mehrere "workers" aufzuteilen (fan-out)


### Schwierigkeiten
Bei dem Austausch zwischen services können einige Probleme vorkommen. Insbesondere da so viele unterschiedliche individuelle komponenten vorhanden sind. Ein beispielproblemfall wäre beispielsweise im fall dass ein Service down wäre. Auf dies müssten alle anderen container, die mit diesem interagieren, reagieren. Hier kann man mit retries und timeouts arbeiten um zu verhindern, dass andere container auch kaputt gehen. Weitere probleme können pfadkollisionen sein, denn jeder service muss einen einzigartigen pfad vom reverse proxy erhalten. Ist dies nicht der fall kann es zu konflikten zwischen resourcen führen. Auch können schemas über die zeit migriren z.b wenn ein neuer Parameter zu einem MQ event hinzugefügt wird was die kompatibilität zwischen komponenten entfernen kann. Ein weiteres mögliches problem ist auch die indempondenz bei anfragen, also dass eine doppelte anfrage (z.b aufgrund eines der obigen fehlern) nicht doppelt ungewollte effekte haben könnte. Beispielsweise dass eine zahlung mehrfach bearbeitet würde.

### Authentication und Authorization
In einem verteilten system muss man Authentifikation (Wer greifft zu?) und Authorisation (Was darf dieser machen) sicher implementieren. Ohne diese mechanismen könnte jeder internetclient auf alle services zugreiffen und diese zu schadhaften zwecken verwenden. Insbesondere da das system verteilt ist macht es nur wenig sinn jeden service individuell sein Auth handeln zu lassen und führt zu viel unnötigen programmieraufwand. Daher macht es sinn diese aufgaben einem Zentralisierten Service zu übergeben und diesen direkt in den Reverse Proxy zu integrieren. Hierbei übernimmt der Service die Rolle der Authentication indem es anhand einer logik (bsp. Benutzername + Passwort) die identität des Nutzers Erkennt und Validiert. Dieser Service übernimmt des weiteren auch die Autorisierung indem er validiert ob ein nutzer einen service verwenden darf. Dieser service wird dann vom reverse proxy verwendet um diese Zugriffsregeln zu durchzusetzen



## Umsetzung in meinem Projekt
### Backup Workflow mit NATS
In projekt verwende ich hauptsächlich Synchrone Schnittstellen wie HTTP für sofortige, synchrone antworten auf anfragen. Einige Prozesse, die jedoch nicht mit priorität "Sofort" laufen müssen (wie beispielsweise der Backupzyklus meiner Services) laufen über nats. Hierbei läuft der Backupprozess wie folgt ab:

*todo for agent: remove this message and update the graph to the newest one from architecture.md*

```mermaid
sequenceDiagram
    participant NATS as NATS 2.14 (JetStream)
    participant Adapter as matrix-adapter
    participant Tuwunel as tuwunel
    participant Worker as backup-worker (restic)
    participant Remote as Off-Box Repo (R2 / B2 / SFTP)

    Note over Worker,NATS: On startup, backup-worker registers schedules.backup.tuwunel (0 3 * * * Europe/Zurich)
    NATS->>Adapter: Fires backup.tuwunel.requested
    Adapter->>Tuwunel: GET /_matrix/client/v3/sync?timeout=0 (capture next_batch)
    Adapter->>Tuwunel: PUT /send/m.room.message ("!admin server backup-database")
    Adapter->>Tuwunel: Long-poll /_matrix/client/v3/sync?since=...
    Tuwunel-->>Adapter: Reply: "Database backup created successfully"
    Adapter->>NATS: Publish backup.tuwunel.snapshot_ready
    NATS->>Worker: Deliver backup.tuwunel.snapshot_ready
    Worker->>Remote: restic backup (:ro db backup + media) & forget --keep-daily 7 --prune
    Remote-->>Worker: Snapshot saved & pruned
    Worker->>NATS: Publish notify.backup ("Tuwunel backup succeeded in X.Xs")
    NATS->>Adapter: Deliver notify.backup
    Adapter->>Tuwunel: Send Matrix DM to DEFAULT_NOTIFY_TARGET
```

*(If any step fails, `matrix-adapter` or `backup-worker` publishes a failure message to `notify.backup`, and JetStream retries delivery according to consumer backoff.)*

Da das senden einer bestätigungsnachricht sowie das Durchführen eines backups hintergrundaufgaben sind, laufen diese über Nats. Dass dies Funktioniert sieht man in meinem Persöhnlichen chat mit dem Bot:
![alt text](image.png)

### AuthN + AuthZ mit Caddy
In meiner Architektur validiert ein dedizierter service nutzer mit der nutzerdatenbank der Matrix Chatapp. Für AuthN wird des nutzers identität gegenüber matrix authentifiziert und anhand eines gruppenchats, welcher einen service representiert, wird dann AuthZ für einen service geregelt. In caddy sieht so also ein gesicherter block aus.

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
Bei den schnittstellen hatte ich alles in allem nur wenige *technische* probleme. Einzig hatte ich einen ärgerlichen bug mit einem Pfadkonflikt der zwischen Prometheus `/assets` und meinem auth service `/assets` auftauchte. Da das frontend des auth service bei jedem anderen service mitgesendet wird, führt dies zu einem konflikt. Lösen konnte ich es aber recht einfach indem ich den assets ordner vom auth gateway in `/auth-assets` umbenannte.

Das Hauptproblem hier lag dabei als ich mir überlegen musste wo ich die asynchronen schnittstellen einbringen wollte. Die restlichen teile der LB waren bereits schnell geplant, einzig zur idee mit dem backup prozess brauchte es eine weile. Hier versuchte ich zusammen mit KI einen guten anwendungsbereich zu etablieren, welcher mir auch praktischen nutzen bringen würde. Andere ideen (wie ein game nur für diese LB oder **nur** der Notification Service) empfand ich als nicht besonders nützlich für meine zwecke. Aufgrund dieser ideenlosigkeit verzögerte ich mein projekt auch recht viel bis ich schliesslich bei einem Bekannten dessen backup kette sah und mir auffiel dass ich überhaupt gar keine backups hatte und dass dies vielleicht eine mögliche integration wäre. Von diesem punkt an konnte ich zusammen mit meinem neuen LLM Harness (google antigravity in vsc statt vorher cherry studio) schnell eine Spezifikation aufbringen und umsetzen.



# Handlungsziel 4:
## Theorie
### Container + Virtualisierung
Beim arbeiten mit Microservices ist es wichtig dass man diese Services überhaupt isolieren kann. Dort kommt die Virtualisierung mit docker ins spiel. So laufen auf meinem homeserver beispielsweise einige services in unterschiedlichsten sprachen:
 - Das auth backend läuft in python
 - Die proxies verwenden go
 - Die homepage basiert auf zu html/css/js compilierten svelte code geservt von nginx
Dass alle diese umgebungen auf meinem Server isoliert laufen können braucht es *virtualisierung*. Das heisst dass prozesse isoliert werden aber trotzdem mit einer abstraktion der unterliegenden Betriebssystemfunktionen interagieren können. Für diese isolation gibt es 2 praktische wege:
**Virtual Machines** sind ein stück software welches wiederrum ein vollständiges betriebssystem für einen prozess ~provided~
**Container** sind die neuere alternative, in diesen wird innenliegenden containern nur die minimal nötigen funktionen eingepackt, was sie für kleinere prozesse effizienter macht

Bei microservices konkret, wie auch auf meinem Homeserver, machen container mehr sinn. Abgesehen von der kleineren grösse und overhead für minimale prozesse gibt es noch einige weitere vorteile:
 - Modularität: container können als fixfertiges paket importiert und verwendet werden. Statt nötige runtimes für sprachen zu installieren kann man einfach `docker compose up -d` und es läuft
 - Sicherheit: Da container isoliert laufen und individuell keinen root access haben erschwert es das übernehmen der host maschine. *(macht dies aber nicht unmöglich)*

### Skalierung
Generell gibt es 2 arten von skalierung:
#### Vertikale Skalierung
Braucht ein prozess mehr ressourcen werden diese alleine von der Hostmaschine bereitgestellt. Braucht also eine datenbank beispielsweise mehr speicherplatz muss die Hostmaschine aufgerüstet werden. Dies ist zwar technisch simpler umzusetzen, jedoch steigen mit dieser methode die skalierungskosten exponentiell. Ein computer mit einer 512GB SSB lässt sich noch einfach auftreiben im vergleich zu einem solchen mit jeweils 2TB, 8TB oder 128TB.

#### Horizontale Skalierung
Braucht in der Horizontalen skalierung ein prozess mehr leistung, wird der prozess selber über mehrere hostmaschinen aufgeteilt. Braucht also eine datenbank mehr speicherplatz kann eine zweite maschine angeschafft werden und die anfgragen werden zwischen den beiden servern aufgeteilt. Dies ist jedoch technisch anspruchsvoller, denn anfragen müssen zustandslos laufen. Der vorteil bei dieser lösung ist aber dass kosten nur linear steigen: Braucht der server 8TB speicher lässt sich der traffic auf jeweils 16 "nodes" mit jeweils 512GB SSD aufteilen. 

### Dokumentation & OpenAPI
Insbesondere in Verteilten systemen ist dokumentation Kritisch. Da die jeweiligen services über Schnittstellen-Verträge kommunizieren ist es wichtig dass diese Schnittstellen-Verträge klar und aktuell dokumentiert sind. 

Hierbei kommt OpenAPI ins spiel, denn es ist ein maschinenlesbares format für genau diese Schnittstellen-Verträge. OpenAPI zu verwenden bringt jedoch noch weitere vorteile als einfache dokumentation, denn als standard gibt es einige tools (wie z.b Swagger) die einem erlauben Automatisierte sowie Manuelle Tests einfach durchzuführen. 

### Überprüfung & Fehlerbehebung
Im vergleich zu Zentralisierten Monolithischen systemen ist das Debuggen von verteilten systemen jedoch um einiges komplizierter. So hat man beispielsweise keinen eindeutigen stack trace, keine zentralisierten logs oder sogar stille fehler dass man fehlverhalten gar nicht erst erkennt.

Wie auch mit jeder anderen Software ist die sicherstellung der Funktionstüchtigkeit auch bei Microservices zentral. So lassen sich die einzelnen technischen komponenten wie auch in den Vorherigen modulen über die bekannten unit tests testen. Was jedoch insbesondere bei verteilten systemen sehr hilfreich sein kann ist das Testen der Fertigen komponenten selber mit integrationstests. So kann man die einhaltung der Schnittstellen-Verträge garantieren. 

Abgesehen von einer Analyse des Codes ist es jedoch auch hilfreich das tatsächlich laufende system zu überprüfen. Der code kann noch so hochwertig sein wenn gewisse entitäten die stromversorgung des staubsaugers über diejenige des Homeservers prioritisieren. Hier kann mit monitoring (z.b Prometheus), healthchecks (Docker /healtz) und Logging (Loki) nachgeholfen werden. Diese tools erlauben die überprüfung der funktionstätigkeit von systemen die im betrieb sind.

Wie ich in meinem projekt zum schluss erkannte haben automatisierte tests zwar einige vorteile wie geschwindigkeit, reproduzierbarkeit und mehr simpilizität, da man keinen komplizierten teststack aufbauen muss um regressionen über 8 container weg zu tracken. Allerdings haben sie jedoch auch einige probleme, denn so kann man primär nur für probleme testen, an die man denkt und langzeitige probleme festzustellen ist auch kritisch. Daher macht es sinn sich nicht nur auf eine der beiden methoden zu fokussieren und neben automatisiertem Testing und Monitoring auch Nutzerfeedback (z.b zu UI/UX und Edge Cases/Bug reports) zu verwenden und auch manuell aufmerksam probleme zu identifizieren.

## Umsetzung in meinem Projekt
### Docker auf meinem Server
Wie im bereich Container bereits erwähnt verwendet mein Homeserver einige docker container die isoliert voneinander arbeiten. So kann ich mein multilinguales homeserver projekt in standardisierte minimale container passen. 

Das hier ist der container des backup workers. Wie man anhand des multistage dockerfiles sieht werden nur die minimal nötigen abhängigkeiten mitgepackt um einen leichten container zu gewährleisten.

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
Da mein homeserver generell recht minimal ist entschied ich mich dafür die skalierbarkeit nicht aktiv zu prioriitsieren. Während die go container alle stateless sind und skalierbar wären verwendet das matrix auth gateway (in python) eine in memory liste `SESSIONS: dict[str, dict] = {}` die ohne weiteres nicht zwischen mehreren instanzen geteilt werden könnte. Wollte ich meinen homeserver jedoch wirklich skalieren müsste ich diesen mechanismus mit einer stateless validation (z.b JWT) ersetzen oder die liste zwischen containern mit beispielsweise Redis teilen.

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
#### Markdown Dokumentationen:
Auch beim dokumentieren war KI sehr hilfreich beteiligt. So konnte ich damit veraltete dokumentationen schnell (und mit schönen grafiken) auf den neusten stand bringen. So enthält auch mein `AGENTS.md` diese klause:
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
Matrix ist kein einzelnes programm sondern eine Spezifikation zum austausch von nachrichten. Daher gibt es eine offizielle spezifikation mit allen endpunkten und wie sie auszusehen haben die die jeweiligen server/clients zu implementieren haben. Diese werden auch von meinen "pseudo clients" wie dem matrix auth gateway oder dem notifier eingehalten. Diese implementieren alle gegen die bestehende *Matrix Client-Server API v3* spezifikation. Beispiele von endpunkten wären z.b: `POST /_matrix/client/v3/login` oder `GET /_matrix/client/v3/rooms/{roomId}/joined_members`


Des weiteren wurde auch ein grossteil des codes in diesem Projekt gegen eine spezifikation von KI modellen implementiert. Ein beispiel hierfür wäre das dokument `TESTING.md` welches als spezifikation für die funktionsweise der Tests diente.
![alt text](image-1.png)

### Fehlerbehebung
Die fehlerbehebung in diesem projekt war auch sehr *interessant*, denn zwar hatte ich bereits vom vorherigen modul die automatisierte CI/CD die mir nach wie vor meinen code überprüft (was mich bereits auch mehrfach rettete):
![alt text](image-2.png)

Aber hatte ich nach wie vor einige probleme die ich nicht hätte voraussehen können mit einfachen unit tests. Beispielsweise lernte ich soeben, als ich nach weihnachten dieses dokument schrieben wollte, dass nach nur schon 7 täglichen backups mein prozess scheinbar gecrasht war oder ähnlich.
![alt text](image-3.png)
*referenzpunkt: heute, an dem tag an dem ich hier schreibe, ist der 30. dezember, wie man sieht läuft es seit dem fix gestern wieder*

Als ich jedoch auf prometheus den status des containers checkte sah es so aus als wäre dieser nach wie vor online.
![alt text](image-4.png)

Was könnte hier nur passiert sein? Da ich keine error nachricht bekommen hatte und auch dieser service lief konnte ich den fehler auf NATS einschliessen. Also validierte ich ob es das geschedulte event noch gab mit dem query `jetstream_stream_total_messages{stream_name="BACKUPS"}`, welches alle 24h die backupchoreographie ausführen sollte und:

![alt text](image-5.png)

Wie sich herausstellte war eine konfiguration dafür verantwortlich, die events maximal 7 Tage zu leben gab, was das wiederholte event nach 7 tagen getimeoutet hatte. 
![alt text](image-7.png)

## Reflexion
Zum schluss fand ich es sehr spannend auf einem grösseren projekt mit einigem authentischen Spec Drift arbeiten zu können für dieses modul. So tauschte ich nämlich die veraltete status API mit prometheus aus was direkt 5 dokumentationen varaltete. Ich fand es auch angenehm dass ich diese dokumentationen schliesslich mit hilfe eines KI agenten dann updaten konnte statt diese manuell updaten zu müssen. 

Leider dufte ich, wie bereits im Fehlerbehebungsteil beschrieben, dann auch herausfinden dass die automatisierten tests doch nicht immer alles aufhalten. Realistisch wäre es nicht dies bereits in der CI zu fangen, jedoch wäre es hier ganz klar nützlich alerts zu bekommen falls es ein solches problem gibt. Anderweitig verzichtete ich nämlich bewusst auf alerts mit dem hintergedanken, dass das hauptproblem bei der Verfügbarkeit meines servers bisher war, dass dieser ausgesteckt wurde was auch den prozess der mir eine nachricht hätte senden sollen heruntergenommen hätte. 

# Allgemeine Reflexion
Am schluss fand ich die arbeit am projekt relativ erfolgreich. Es half sicher auch dass ich bereits ein projekt hatte auf dem ich aufbauen konnte. Trotzdem, oder vielleicht genau desswegen, hatte ich jedoch einige probleme damit einen passenden inhalt zu finden der sich für dieses modul eignete. Erst mit der backup idee konnte ich richtig loslegen.

Auch lief der generelle umgang mit KI in diesem modul ein gutes stück lockerer. Der wechsel von selbstgebastelten cherry studio mit schwächeren modellen mit GLM 5.2 zu gemini machte den ganzen workflow recht viel einfacher. Ich konnte auch mit spec driven development experimentieren was mir eine saubere balance zwischen funktionsverständniss und effizienz gab. 

Um ehrlich zu sein wäre es gut möglich gewesen den homeserver als einen monolithen aufzubauen und vielleicht sogar besser denn ich hätte so den footprint von mehreren runtimes drastisch kürzen können. Trotzdem finde ich die entscheidung microservices zu verwenden immer noch sinnvoll denn so kann ich modular komponenten hinzufügen und entfernen.

In der nahen zukunft werde ich meinen homeserver mit einem 2. Raspberry Pi erweitern und da ist es mit microservices sehr viel einfacher die prozesse auf 2 hosts aufzuteilen als bei einem monolithen. Zudem habe ich auch gelernt, dass ich evtl. doch externe alerts brauche. Evtl nicht für server downtime sondern für ebensolche probleme wie fehlende backups. 