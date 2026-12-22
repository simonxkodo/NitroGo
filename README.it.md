<p align="center">
  <img src="build/appicon.png" alt="Icona di NitroGo" width="128" height="128">
</p>

<h1 align="center">NitroGo</h1>

<p align="center">
  <a href="README.md">English</a> · <b>Italiano</b>
</p>

App per inviare file tra computer della stessa rete, **compatibile con NitroShare 0.3.x**.
Trova i dispositivi NitroShare (e gli altri NitroGo) nella rete locale e scambia file
con loro, in entrambe le direzioni.

Ci sono due versioni, che condividono le stesse impostazioni:

- **NitroGo**, l'app con finestra, per macOS e Windows;
- **nitrogo**, lo strumento da riga di comando, per macOS, Windows e Linux.

## Scaricare

Gli eseguibili vengono prodotti dalle GitHub Actions:

- **Versioni pubblicate:** pagina *Releases* del repository, create da un tag `vX.Y.Z`.
- **Mac:** usa `NitroGo-<versione>-macos-universal.dmg` (c'è anche come `.zip`).
- **Windows:** usa `NitroGo-<versione>-windows-amd64-setup.exe` (`arm64` solo per PC con
  processore ARM).
- **Ultima build di `main`:** scheda *Actions* → ultima esecuzione di *Build* → *Artifacts*
  (`macos`, `windows`, `cli`).

### Installazione su macOS

Apri il file `.dmg` e trascina **NitroGo** sulla cartella **Applicazioni** che compare accanto.

L'app è firmata e notarizzata da Apple: si apre con un doppio clic. macOS chiede solo
conferma perché è stata scaricata da Internet.

Al primo avvio macOS chiede il permesso di accedere alla **rete locale**: va concesso,
altrimenti NitroGo non vede gli altri dispositivi. Si può cambiare da
Impostazioni di Sistema → Privacy e sicurezza → Rete locale.

Le build di prova prese dalla scheda *Actions* di un fork, senza i secrets di firma, non
sono notarizzate. Al primo avvio macOS le blocca: scegli **Fine**, poi Impostazioni di
Sistema → Privacy e sicurezza → **Apri comunque**.

### Installazione su Windows

Avvia `NitroGo-<versione>-windows-amd64-setup.exe`. Installa NitroGo solo per il tuo utente,
senza permessi di amministratore, in `%LOCALAPPDATA%\Programs\NitroGo`, e lo aggiunge al menu
Start e a Impostazioni → App (da cui si disinstalla). Installare una versione più recente
la aggiorna mantenendo le impostazioni.

SmartScreen può mostrare "Windows ha protetto il PC": scegli **Ulteriori informazioni** →
**Esegui comunque**. Quando il firewall lo chiede, consenti l'accesso almeno alle reti
**private**.

C'è anche una versione portatile (`…-portable.zip`), senza installazione. Se la usi con
l'avvio automatico, lascia l'`.exe` dove si trova: se lo sposti, aprilo una volta dalla
nuova posizione.

### Se qualcosa non va

NitroGo scrive un file di log e, se non riesce ad avviarsi, mostra un messaggio:

- macOS: `~/Library/Application Support/nitrogo/nitrogo.log`
- Windows: `%AppData%\nitrogo\nitrogo.log`
- Linux: `~/.config/nitrogo/nitrogo.log`

Allegalo quando segnali un problema.

## L'app

- I dispositivi trovati compaiono da soli. Se non compaiono (firewall, router che isola il
  Wi-Fi) si possono aggiungere **con l'indirizzo IP o il nome**.
- NitroGo ricorda i dispositivi visti negli ultimi 30 giorni e all'apertura li cerca
  direttamente. Se sulla rete locale non ne trova nessuno, **Cerca nella rete** chiede una
  volta a ogni indirizzo (solo su reti private con al massimo 254 indirizzi, mai su una VPN).
- Con tanti dispositivi, scrivi nel campo sopra l'elenco per **filtrarlo** per nome o indirizzo.
- Funziona anche su **Tailscale**: vedi sotto.
- Per inviare, **trascina file o cartelle su un dispositivo** oppure usa "File…" / "Cartella…".
- Si può inviare anche **dal Finder o da Esplora risorse**, scegliendo poi il dispositivo:
  - Windows: tasto destro → **Invia con NitroGo** (su Windows 11 sotto "Mostra altre opzioni"),
    oppure tasto destro → **Invia a** → **NitroGo**. Li aggiunge l'installer.
  - macOS: tasto destro → **Apri con** → **NitroGo**, oppure tasto destro → **Servizi** →
    **Invia con NitroGo**.
- Per inviare **un testo o un link**, usa "Testo…" su un dispositivo: scrivilo o incollalo
  dagli appunti ("Incolla dagli appunti"), poi Invia (o Ctrl+Invio, ⌘+Invio su Mac).
  L'altro dispositivo lo mostra con i pulsanti **Copia** e **Apri link**; dalle impostazioni
  si può far copiare negli appunti in automatico ogni testo ricevuto. Fino a 1 MB.
  NitroShare originale riceve il testo come file `.txt`.
- Quando arriva qualcosa e la finestra non è in primo piano, compare una **notifica di
  sistema**: cliccandola si apre NitroGo. Si può disattivare dalle impostazioni.
- Quando esce una nuova versione, in alto compare una piccola etichetta **Aggiornamento
  disponibile**: cliccandola si apre la pagina di download. NitroGo chiede a GitHub una
  volta al giorno qual è l'ultima release (non invia nulla su di te e non scarica niente da
  solo). Si può disattivare dalle impostazioni.
- Prima di ricevere, NitroGo **chiede conferma**. Dalle impostazioni si può accettare
  tutto automaticamente.
- Se chiudi la finestra, NitroGo resta attivo nella barra dei menu (Mac) o nell'area di
  notifica (Windows) e continua a ricevere. Per uscire usa il menu dell'icona.
- NitroGo **si apre all'accesso**, solo nella barra dei menu o nell'area di notifica, così
  è sempre pronto a ricevere. Si può disattivare dalle impostazioni. Su macOS compare in
  Impostazioni di Sistema → Generali → Elementi login, sotto "Consenti in background".
- Se NitroShare è aperto sullo stesso computer, NitroGo riceve su un'altra porta e lo
  annuncia agli altri dispositivi, quindi funzionano tutti e due.
- L'interfaccia è in **inglese, italiano, spagnolo e portoghese**, scelta in base alla lingua
  del sistema. Si può cambiare dalle impostazioni.

## Telefoni (Android e iOS) — anteprima

La stessa app gira sui telefoni grazie al supporto mobile di Wails: stesso codice e stessa
interfaccia, adattata agli schermi piccoli.

- **Android:** l'APK viene prodotto dal workflow *Mobile*, da avviare a mano (Actions → Mobile →
  Run workflow → artifact `android`); non viene ancora allegato alle release. I file ricevuti
  finiscono in `Download/NitroGo`.
- **iOS:** il workflow *Mobile* con "testflight" compila l'app per iPhone, la firma e la
  carica su App Store Connect, da dove si installa con TestFlight. Servono i segreti elencati
  in cima a `scripts/ios-testflight.sh` (un certificato Apple Distribution e un profilo App
  Store per `com.kodobeat.nitrogo`). I file ricevuti compaiono nell'app File sotto
  *iPhone › NitroGo*.

Limiti attuali sui telefoni:

- l'app invia e riceve solo mentre è aperta in primo piano;
- su iOS l'entitlement *multicast networking* di Apple (richiesto, non ancora concesso) è il
  requisito ufficiale per il broadcast. Nelle nostre prove un iPhone e i computer sulla stessa
  rete Wi-Fi si trovano anche senza; se non succede, si aggiunge il dispositivo con
  l'indirizzo IP;
- non si può ancora condividere verso NitroGo da altre app (il menu Condividi di sistema): i
  file si scelgono dentro NitroGo, con "Foto…" (libreria Foto di iOS) oppure "File…". Foto e
  video vengono inviati come originali; la conversione in JPEG e H.264, apribili da qualunque
  computer, è un'opzione nelle impostazioni.

## Su Tailscale

NitroGo funziona tra i dispositivi della stessa rete [Tailscale](https://tailscale.com), a
casa o fuori, con in più la cifratura di Tailscale.

- **Sui computer** con Tailscale installato, NitroGo gli chiede quali dispositivi sono
  collegati e cerca NitroGo su ciascuno: compaiono da soli nella lista, con l'etichetta
  *Tailscale*.
- **I telefoni** non possono interrogare Tailscale, ma rispondono al computer che li cerca:
  telefono e computer si vedono a vicenda. Tra due telefoni, l'altro va aggiunto a mano.
- Si può sempre aggiungere un dispositivo **con il suo indirizzo Tailscale o il nome
  MagicDNS** (`100.x.y.z`, `pc-ufficio`, `pc-ufficio.tailnet.ts.net`); basta farlo su un lato.
- NitroShare originale si annuncia solo in broadcast, che Tailscale non trasporta: va
  aggiunto a mano.

La velocità dipende da Tailscale: con un collegamento diretto è vicina a quella della rete
locale, con uno rimbalzato (DERP) è molto più bassa.

## La riga di comando

```bash
nitrogo receive                         # resta in attesa di file e si fa vedere in rete
nitrogo peers                           # elenca i dispositivi trovati
nitrogo send -to "PC-Ufficio" foto.jpg Documenti/
nitrogo send -to 192.168.1.20 file.zip  # per indirizzo, anche se il broadcast è bloccato
nitrogo send -to "PC-Ufficio" -text "https://example.com"
pbpaste | nitrogo send -to "PC-Ufficio" -text -   # testo dallo standard input
nitrogo id                              # nome, id e dove sono le impostazioni
```

Opzioni utili: `-name "Mac di Simon"` (il nome mostrato agli altri, viene salvato),
`receive -dir PERCORSO`, `receive -port N`. I testi ricevuti da `nitrogo receive` vengono
scritti sullo standard output.

## Differenze rispetto a NitroShare 0.3.4

| Problema in NitroShare 0.3.4 | NitroGo |
|---|---|
| Se il broadcast UDP è bloccato i dispositivi non si vedono, e non c'è un piano B | Si possono aggiungere con l'indirizzo IP |
| File dal Mac con `: ? * " < > \|` nel nome, o che finiscono con un punto o uno spazio, falliscono su Windows | I nomi vengono resi validi su Windows (`Note: bozza.txt` diventa `Note_ bozza.txt`) |
| Il nome ricevuto non viene controllato: `../../file` scrive fuori dalla cartella di download | Viene rifiutato con un errore |
| Un trasferimento interrotto lascia file troncati col nome vero | Si scrive su un file nascosto `.nitrogo-part` che viene rinominato solo a trasferimento completato |
| Riceve tutto senza chiedere | Chiede conferma (disattivabile) |
| Le date di modifica vanno perse | Vengono conservate |
| Solo file | Anche testi e link, con gli appunti |

Non ancora supportato: **TLS**. Un dispositivo NitroShare con TLS attivo viene segnalato,
ma per scambiare file con lui bisogna disattivare TLS nelle sue impostazioni.

## Struttura

```
nitro/          protocollo NitroShare 0.3, ricerca dei dispositivi, impostazioni (con i test)
cmd/nitrogo/    lo strumento da riga di comando
main.go, app.go l'app (Wails v3): finestra, icona nella barra, drag & drop
platform.go     ciò che cambia sui telefoni (memoria, file ricevuti, niente barra)
frontend/       l'interfaccia (HTML, CSS e JavaScript, senza passaggi di build);
                i testi tradotti sono in frontend/i18n.js e messages.go
build/          icone e Info.plist per macOS, installer per Windows,
                progetti Android e iOS (build/android, build/ios)
.github/        compilazione per macOS e Windows, e pubblicazione delle release
```

## Compilare

Serve Go 1.26 o successivo.

```bash
go test ./nitro/...                          # i test del protocollo
go build -o nitrogo ./cmd/nitrogo            # la riga di comando, su qualunque sistema
```

L'app si compila sul sistema di destinazione: sul Mac basta `go build .`. Su Linux servono
`libgtk-4-dev` e `libwebkitgtk-6.0-dev`. L'`.exe` per Windows si può compilare anche da
Mac o Linux:

```bash
GOOS=windows GOARCH=amd64 go build -ldflags "-H windowsgui" -o NitroGo.exe .
```

Per un `.app` completo, con icona e permesso "Rete locale", vedi i passi del job `macos` in
`.github/workflows/build.yml`.

### Compilare le app per telefono

Installa la CLI di Wails (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`), poi:

```bash
wails3 task android:package     # servono Android SDK, NDK r29 e un JDK → bin/NitroGo.apk
wails3 task ios:package         # serve un Mac con Xcode → bin/NitroGo.app (Simulatore)
```

L'identificativo dell'app sui due store è `com.kodobeat.nitrogo`.

### Firma e notarizzazione per macOS

Il job `macos` firma l'app con un certificato **Developer ID Application** e la fa
notarizzare da Apple se nel repository ci sono questi *secrets*
(Settings → Secrets and variables → Actions):

| Secret | Contenuto |
|---|---|
| `MACOS_CERTIFICATE` | il certificato Developer ID Application esportato in `.p12`, codificato in base64 |
| `MACOS_CERTIFICATE_PASSWORD` | la password scelta esportando il `.p12` |
| `NOTARY_KEY` | la chiave API di App Store Connect (`.p8`), codificata in base64 |
| `NOTARY_KEY_ID` | il Key ID della chiave |
| `NOTARY_ISSUER_ID` | l'Issuer ID di App Store Connect |

Senza i secrets l'app riceve solo la firma ad hoc e al primo avvio va sbloccata a mano.

### Pubblicare una versione

```bash
git tag v0.2.0
git push origin v0.2.0
```

Le Actions compilano tutto e creano la release con i file allegati. In alternativa si può
creare la release dal sito di GitHub, con un nuovo tag: le Actions le allegano i file.

### Aggiungere una lingua

Aggiungi la lingua in `supportedLanguages` (`lang.go`), i testi in `messages.go` e in
`frontend/i18n.js`, e il codice in `CFBundleLocalizations` di `build/darwin/Info.plist`.
`node scripts/check-i18n.mjs` controlla che non manchi nessun testo.

## Rete

- UDP **40816**: ricerca dei dispositivi (broadcast ogni 5 secondi, e direttamente a quelli già visti)
- TCP **40818**: trasferimento

## Protocollo (NitroShare 0.3.x)

Ogni pacchetto TCP ha questa forma: `int32 little-endian (lunghezza di tipo + dati)` | `1 byte tipo` | `dati`.
Tipi: 0 successo, 1 errore (testo UTF-8), 2 JSON, 3 dati binari.

1. Il mittente invia un JSON `{"name","size","count"}`.
2. Per ogni elemento, un JSON `{"name","directory","created","last_modified","last_read","size"}`
   e, se è un file, il contenuto in pacchetti binari da 64 KiB.
3. Il destinatario risponde con un pacchetto di successo o di errore.

**Attenzione:** NitroShare legge i numeri con `toString()`, quindi porta, dimensioni e
date vanno inviate come stringhe JSON (`"40818"`, non `40818`).

**Estensione di NitroGo:** un annuncio inviato a un indirizzo preciso, invece che in
broadcast, porta `"direct": true`, e il NitroGo che lo riceve risponde con il proprio annuncio
(senza il contrassegno). È così che i dispositivi si trovano dove il broadcast non arriva,
come su Tailscale. NitroShare ignora il campo in più.

**Estensione di NitroGo:** un testo viene inviato come un normale file `.txt`, con
`"nitrogo_text": true` nell'intestazione del trasferimento e in quella dell'elemento.
NitroGo lo tiene in memoria e lo mostra invece di salvarlo; NitroShare ignora il campo e
salva il file.

## Ringraziamenti

Un grande grazie a **Nathan Osman**, l'autore di [NitroShare](https://github.com/nitroshare).
Per anni NitroShare ha reso semplice e gratuito lo scambio di file tra computer per
tantissime persone, e il suo protocollo, chiaro e ben progettato, è ciò che ha reso possibile
NitroGo: è studiandolo che NitroGo ha imparato a parlare con tutti i dispositivi NitroShare.

## Licenza

MIT, vedi [LICENSE](LICENSE). © 2026 Kodobeat S.r.l.

NitroGo è un progetto indipendente, non affiliato a NitroShare né approvato dai suoi autori:
ne implementa il protocollo per essere compatibile, senza riusarne il codice.
