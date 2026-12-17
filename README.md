# NitroGo

Client da riga di comando **compatibile con NitroShare 0.3.x**. Trova i dispositivi
NitroShare nella rete locale e scambia file con loro, in entrambe le direzioni.
È un singolo eseguibile, senza Qt e senza altre dipendenze.

È un prototipo: non ha interfaccia grafica e non supporta TLS.

## Uso

```bash
nitrogo receive                         # resta in attesa di file e si fa vedere in rete
nitrogo peers                           # elenca i dispositivi NitroShare trovati
nitrogo send -to "PC-Ufficio" foto.jpg Documenti/
nitrogo send -to 192.168.1.20 file.zip  # per indirizzo, anche se il broadcast è bloccato
```

Opzioni utili:

- `-name "Mac di Simon"`: il nome con cui il dispositivo compare agli altri (viene salvato).
- `receive -dir PERCORSO`: dove salvare i file (predefinito: `~/Downloads/NitroShare`).
- `receive -port N`: la porta TCP (predefinita: 40818, la stessa di NitroShare).

## Differenze rispetto a NitroShare 0.3.4

| Problema in NitroShare 0.3.4 | nitrogo |
|---|---|
| Se il broadcast UDP è bloccato i dispositivi non si vedono, e non c'è un piano B | `send -to IP` funziona anche senza broadcast |
| File dal Mac con `: ? * " < > \|` nel nome, o che finiscono con un punto o uno spazio, falliscono su Windows | I nomi vengono resi validi su Windows (`Note: bozza.txt` diventa `Note_ bozza.txt`) |
| Il nome ricevuto non viene controllato: `../../file` scrive fuori dalla cartella di download | Viene rifiutato con un errore |
| Un trasferimento interrotto lascia file troncati col nome vero | Si scrive su un file `.nitrogo-part` che viene rinominato solo a trasferimento completato |
| Le date di modifica vanno perse | Vengono conservate |

## Compilare

```bash
go test ./...
GOOS=darwin  GOARCH=arm64 go build -o dist/nitrogo-darwin-arm64 .
GOOS=windows GOARCH=amd64 go build -o dist/nitrogo-windows-amd64.exe .
```

## Rete

- UDP **40816**: ricerca dei dispositivi (broadcast ogni 5 secondi)
- TCP **40818**: trasferimento

Su Windows, al primo avvio di `receive`, consenti l'accesso quando il firewall lo chiede,
almeno per le reti **private**. Su macOS concedi il permesso "Rete locale" al Terminale,
o all'app da cui lanci nitrogo.

## Protocollo (NitroShare 0.3.x)

Ogni pacchetto TCP ha questa forma: `int32 little-endian (lunghezza di tipo + dati)` | `1 byte tipo` | `dati`.
Tipi: 0 successo, 1 errore (testo UTF-8), 2 JSON, 3 dati binari.

1. Il mittente invia un JSON `{"name","size","count"}`.
2. Per ogni elemento, un JSON `{"name","directory","created","last_modified","last_read","size"}`
   e, se è un file, il contenuto in pacchetti binari da 64 KiB.
3. Il destinatario risponde con un pacchetto di successo o di errore.

**Attenzione:** NitroShare legge i numeri con `toString()`, quindi porta, dimensioni e
date vanno inviate come stringhe JSON (`"40818"`, non `40818`).
