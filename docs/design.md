# GPM — Gerenciador de Gamepads para Windows

## 1. Objetivo

O Windows oferece pouco para gerenciar controles: o painel `joy.cpl` é antigo e não diz
qual é a plataforma do controle, não guarda configuração por dispositivo e não avisa quando um
controle conecta. O GPM roda em segundo plano, percebe a conexão ou desconexão de qualquer
controle (USB ou Bluetooth), abre uma janela para gerenciá-lo e **lembra a configuração de
cada dispositivo**.

### Escopo do MVP

| Dentro | Fora (fases futuras) |
|---|---|
| App na bandeja, inicia com o login, instância única | Windows Service (Session 0) |
| Detecção de conexão/desconexão USB e Bluetooth (HID + XInput) | Remapeamento aplicado aos jogos (driver virtual + HidHide) |
| Identificação de plataforma por VID/PID (Xbox, PlayStation, Switch, Wii…) | Rumble, LEDs, bateria por protocolo proprietário |
| Perfil salvo por dispositivo: apelido, cor, plataforma, mapa de botões, zona morta | Sincronização em nuvem |
| Mosaico com o estado ao vivo de todos os controles ao mesmo tempo (botões, eixos e direcional) | Calibração gravada no driver |
| Layout visual selecionável: Xbox, PlayStation, Switch Pro, Wii Remote, GameCube, Steam Deck, Arcade, Genérico | Editor de layouts personalizados |

## 2. Stack

- **Go + Wails v3** (UI no WebView2, que já vem no Windows 11). Executável único de ~10 MB.
- Frontend em HTML/CSS/JS puro, embutido no binário, sem etapa de build com Node.
- APIs Win32 chamadas direto de Go (`golang.org/x/sys/windows`, sem cgo):
  - `cfgmgr32.dll`: `CM_Register_Notification`, `CM_Get_Device_Interface_List`, propriedades de devnode
  - `hid.dll`: `HidD_GetAttributes`, `HidD_GetProductString`, `HidP_GetCaps`, `HidP_GetUsages`, `HidP_GetUsageValue`
  - `xinput1_4.dll`: `XInputGetState`

## 3. Arquitetura

```
┌──────────────────────────── gpm.exe (processo do usuário) ────────────────────────────┐
│                                                                                       │
│  ┌──────────────┐ sinal  ┌──────────────┐ diff   ┌──────────────┐ eventos ┌─────────┐ │
│  │  Watcher     │──────▶ │  Enumerator  │──────▶ │   Manager    │───────▶ │  GUI    │ │
│  │ CM_Register_ │debounce│ HID + XUSB   │ snapshot│ connect/    │ Wails   │ WebView2│ │
│  │ Notification │ 300 ms │ interfaces   │        │ disconnect   │ events  │         │ │
│  └──────────────┘        └──────────────┘        └──────┬───────┘         └────┬────┘ │
│                                                         │ perfil por chave     │ bind │
│                                                   ┌─────▼───────┐        ┌─────▼────┐ │
│                                                   │ ProfileStore│◀──────▶│ Service  │ │
│                                                   │ JSON em     │        │ (métodos │ │
│                                                   │ %APPDATA%   │        │  p/ UI)  │ │
│                                                   └─────────────┘        └─────┬────┘ │
│                                                                          ┌─────▼────┐ │
│  Bandeja: Abrir · Iniciar com o Windows · Sair                           │ Tester   │ │
│                                                                          │ HID/XInp │ │
│                                                                          └──────────┘ │
└───────────────────────────────────────────────────────────────────────────────────────┘
```

### 3.1 Detecção (Watcher + Enumerator)

- O Watcher registra `CM_Register_Notification` para duas classes de interface:
  - `GUID_DEVINTERFACE_HID` `{4D1E55B2-F16F-11CF-88CB-001111000030}` cobre controles HID por USB, Bluetooth clássico e BLE;
  - `GUID_DEVINTERFACE_XUSB` `{EC87F1E3-C13B-4100-B5F7-8B84D54260CB}` cobre controles Xbox por USB, que usam XInput e **não** expõem HID.
- O callback roda numa thread do pool do Windows e só manda um sinal para um canal. Um
  *debounce* de 300 ms junta a rajada de eventos (um controle cria várias interfaces).
- Depois do debounce, o Enumerator relista as interfaces presentes. O Manager compara com o
  snapshot anterior e emite `device:connected` / `device:disconnected`. Relistar tudo é mais
  robusto que interpretar cada evento.
- Filtro HID: só entram coleções de topo com `UsagePage 0x01` e `Usage` 0x04 (joystick),
  0x05 (gamepad) ou 0x08 (multi-axis).
- Barramento, tirado do caminho da interface:
  `{00001124-…}` = Bluetooth, `{00001812-…}` = Bluetooth LE, caso contrário USB.

### 3.2 Identificação de plataforma

Tabela VID/PID (`internal/devices/platform.go`):

| VID | Fabricante | Plataforma |
|---|---|---|
| 045E | Microsoft | Xbox |
| 054C | Sony | PlayStation (DS3, DS4, DualSense, Edge) |
| 057E | Nintendo | Switch (Pro, Joy-Con, SNES), Wii (Wiimote, Wii U Pro), GameCube (adaptador) |
| 28DE | Valve | Steam |
| 0F0D, 0E6F, 24C6, 046D, 2DC8 | Hori, PDP, PowerA, Logitech, 8BitDo | por PID; senão "Genérico" |

A plataforma **Arcade** não é detectada sozinha (sticks de luta usam o VID/PID do modo que
emulam). O usuário escolhe no perfil. Os botões são numerados por posição no padrão Vewlix:
fileira de cima 1–4 = `west, north, r1, l1`; fileira de baixo 5–8 = `south, east, r2, l2`.

Controles cujo caminho HID contém `IG_` usam o driver `xinputhid` e são tratados como XInput.
O usuário pode **sobrescrever** a plataforma no perfil (útil para 8BitDo e clones, que mudam de
modo).

### 3.3 Identidade do dispositivo e perfis

A chave do perfil é `VID:PID:SERIAL`, ou `VID:PID` quando não existe serial estável.

- HID: `HidD_GetSerialNumberString`. DS4, DualSense e Switch Pro por Bluetooth devolvem o MAC.
- XUSB: último segmento do InstanceId USB, desde que não contenha `&` (um `&` indica ID gerado
  pela porta, que não é estável).
- Se não houver perfil exato, o app usa o perfil do **modelo** (`VID:PID`) como modelo inicial.
  Assim, dois controles idênticos sem serial compartilham configuração.

Arquivo: `%APPDATA%\GPM\profiles.json`. A gravação é atômica (escreve em temp e renomeia).

```json
{
  "version": 1,
  "profiles": {
    "054C:09CC:a4:ae:12:34:56:78": {
      "key": "054C:09CC:a4:ae:12:34:56:78",
      "vid": "054C", "pid": "09CC",
      "alias": "DS4 do sofá",
      "platform": "playstation",
      "layout": "arcade",
      "buttonMap": { "btn:1": "west", "btn:2": "south", "btn:3": "east", "btn:4": "north" },
      "deadzone": 0.08,
      "invertY": false,
      "firstSeen": "2026-12-27T13:00:00Z",
      "lastSeen":  "2026-12-27T13:05:00Z"
    }
  }
}
```

`layout` é só o desenho usado pela GUI; vazio = o padrão da plataforma. Plataforma e layout são
independentes: um stick arcade em modo PlayStation pode usar o desenho arcade com rótulos
□△R1L1/✕○R2L2.

`buttonMap` liga uma **entrada física** (`btn:N` = usage de botão HID, `axis:X`, `hat`) a um
**botão lógico** com nome neutro (`south/east/west/north`, `l1`, `r1`, `select`, `start`…).
A UI mostra o rótulo da plataforma (A/B/X/Y, ✕/○/□/△, B/A/Y/X). No MVP o mapa serve ao
testador e à documentação do controle. Na fase 2 ele será a entrada do remapeador.

### 3.4 Testador ao vivo

- **HID**: abre o dispositivo com `FILE_FLAG_OVERLAPPED` e lê relatórios de entrada numa
  goroutine. A decodificação é genérica, pelo descritor HID: `HidP_GetButtonCaps`,
  `HidP_GetValueCaps`, `HidP_GetUsages` e `HidP_GetUsageValue`. Os eixos são normalizados para
  −1…1 pelo LogicalMin/Max; o direcional (usage 0x39) vira um ângulo.
- **XInput**: `XInputGetState` a 120 Hz. O Windows não diz qual slot (0–3) corresponde a qual
  interface XUSB. Cada controle recebe o primeiro slot livre e o mantém; um controle recém-conectado
  fica com o slot que acabou de ser ocupado. Com vários já ligados ao abrir o app a ordem é um
  palpite: a UI deixa corrigir o slot, trocando com o controle que o usa.
- **Vários ao mesmo tempo**: `tester.Pool` mantém uma sessão por controle enquanto a janela está
  visível e para todas quando ela é fechada. O que não abre é tentado de novo a cada segundo.
- O estado vai para a UI pelo evento `tester:state`, enviado só quando muda e no máximo a cada
  16 ms.
- Limitações: Wiimote e Joy-Con por Bluetooth só mandam relatório completo depois de um
  comando de inicialização proprietário, que fica para a fase 2.

### 3.5 GUI e ciclo de vida

- Ao iniciar, só o ícone da bandeja aparece. `--show` abre a janela.
- A tela principal é um **mosaico** (grade ou linha, preferência em `localStorage`) com todos os
  controles ao vivo. **Configurar** abre o painel de um controle no lugar do mosaico.
- **Ao conectar**, a janela aparece e o novo controle é destacado no mosaico (evento
  `ui:focus-device`). Se um painel estiver aberto, ele continua aberto: só um aviso aparece.
- Ao desconectar, a janela aparece com a lista atualizada.
- Uma opção desativa a abertura automática.
- Os eventos do backend são tratados em fila no frontend, para que a atualização da lista e o
  foco no novo dispositivo não disputem a seleção.

### 3.5.1 Overlay e modo debug

- O overlay (`overlay.go`, `frontend/overlay.*`) é uma segunda janela Wails transparente, com
  `WS_EX_TRANSPARENT | WS_EX_NOACTIVATE | WS_EX_TOPMOST`: não recebe cliques nem foco. É criada só
  quando ativada. Os controles são lidos enquanto a janela principal ou o overlay estiver visível.
- `SetOverlayInputs(false)` esconde os botões apertados do overlay, inclusive no log do modo debug
  (fica só a contagem de alertas), para não revelar as jogadas em partidas locais.
- O modo debug só existe com o overlay ligado e não é lembrado entre execuções. `internal/inputlog`
  recebe todas as leituras (`Sink.OnRaw`, antes do limite de 16 ms) e grava pressionar/soltar em CSV.
  Direções de analógico e direcional contam como botões, com histerese.
- Sinais de falha: solta e volta em até 20 ms, toque menor que 10 ms, ainda pressionado no fim, e
  entradas esperadas (mapa salvo, ou as declaradas pelo controle) sem nenhum registro. No XInput a
  leitura ocorre a cada 8 ms, então falhas mais curtas podem não aparecer.

### 3.5.2 Layouts

`frontend/layouts.js` descreve cada desenho de forma declarativa: corpo, `btn`, `trigger`,
`stick`, `dpad`, decoração. Um único renderizador gera o SVG. Os rótulos vêm da plataforma
escolhida, e o estado ao vivo é aplicado por atributos (`data-logical`, `data-stick`,
`data-fill`), então qualquer layout funciona com qualquer controle. Gatilhos analógicos contam
como pressionados depois da metade do curso, o que permite desenhá-los como botões no arcade.
A alavanca do arcade segue o direcional e também o analógico esquerdo. No mapa de botões, os
botões que o layout atual não desenha aparecem esmaecidos.
- Fechar a janela só a esconde. "Sair" fica no menu da bandeja.
- "Iniciar com o Windows" usa o `app.Autostart` do Wails (chave `Run` do usuário, sem admin).
- Instância única: abrir de novo traz a janela existente para frente.

### 3.6 API exposta à UI (`GPMService`)

| Método | Descrição |
|---|---|
| `ListDevices() []DeviceView` | Dispositivos conectados, cada um com seu perfil |
| `SaveProfile(Profile) error` | Salva apelido, cor, plataforma, mapa, zona morta |
| `ForgetProfile(key)` | Apaga um perfil |
| `ListProfiles() []Profile` | Perfis conhecidos, inclusive de dispositivos desconectados |
| `TesterStatus()` / `SetXInputSlot(deviceID, slot)` | Situação da leitura ao vivo e slot XInput de cada controle |
| `GetSettings()` / `SetAutostart(bool)` / `SetPopupOnChange(bool)` | Preferências |
| `SetOverlay(bool)` / `SetOverlayCorner(canto)` / `SetOverlayInputs(bool)` | Overlay |
| `OpenWindowsTool(nome)` | Abre as telas de Bluetooth e de controles do Windows (ajuda) |
| `SetDebug(bool)` / `OpenLogFolder()` | Gravação de botões |
| `SteamStatus()` / `SteamPreview(deviceID)` / `ApplyToSteam(deviceID)` | Integração com a Steam (3.7) |

Eventos: `device:connected`, `device:disconnected`, `devices:changed`, `tester:state`, `tester:status`,
`profiles:changed`, `settings:changed`, `debug:event`, `debug:summary`, `steam:applied`, `steam:error`.

### 3.7 Integração com a Steam

Objetivo: jogos que leem XInput (por exemplo, Soul Calibur VI) recebem o controle genérico já com
os botões na posição certa, via Steam Input.

- **Onde.** A Steam guarda os mapeamentos de controles genéricos em `<Steam>\config\config.vdf`,
  chave `InstallConfigStore > SDL_GamepadBind`. O valor é uma string VDF com uma linha SDL por
  controle, separadas por LF: `GUID,Nome,a:b2,b:b1,…,platform:Windows,`.
- **GUID.** `03000000` + VID LE + `0000` + PID LE + `0000` + `00000000`. É o formato do SDL para
  DirectInput. Versão, CRC do nome e driver ficam zerados, porque o SDL os ignora na
  comparação; a entrada que a própria Steam grava para o Ipega 1949:0402 segue esse formato.
- **Numeração.** `bN` é o índice do botão HID (Button page) em ordem crescente de usage. `aN` é o
  índice do eixo na ordem do DirectInput (X, Y, Z, Rx, Ry, Rz, Slider, Dial, Wheel), contando só
  os eixos que existem no dispositivo. `h0.1/2/4/8` são as direções do hat. `hid.ReadLayout` lê
  isso do descritor.
- **Conversão** (`steam.BuildMapping`). Os botões lógicos do GPM são posicionais e o SDL também:
  `south→a`, `east→b`, `west→x`, `north→y`, `l1/r1→left/rightshoulder`, `l2/r2→triggers`,
  `select→back`, `home→guide` etc. Os sticks seguem a mesma heurística do testador:
  Z/Rz é o stick direito quando os dois existem; senão, Rx/Ry. Com `invertY` o eixo vertical recebe `~`.
  Só funciona para controles HID; XInput a Steam já reconhece sozinha.
- **Escrita** (`steam.WriteBindings`). Edição textual mínima: só o valor de `SDL_GamepadBind` muda,
  e a linha do mesmo GUID é substituída. Antes da primeira alteração o GPM salva
  `config.vdf.gpm-original`, e a cada escrita `config.vdf.gpm-bak`. A troca do arquivo é
  atômica (tmp + rename).
- **Steam aberta.** A Steam só lê o arquivo ao iniciar e o reescreve da memória ao sair. Por isso o
  GPM grava na hora e, se `steam.exe` estiver rodando, espera o processo terminar
  (`WaitForSingleObject`) e grava de novo (`steam:applied`). A UI sempre termina com o aviso
  **"Reinicie a Steam para atualizar o mapeamento."**
- **Limites.** Só vale para jogos abertos pela Steam com Steam Input ligado. A **ordem dos
  jogadores** não é controlada: depende da Steam e da ordem de conexão. Isso fica para a fase 3.

## 4. Fases

1. **MVP (este esqueleto)**: detecção, identificação, perfis, testador, bandeja, autostart.
2. **Protocolos nativos**: inicialização de Wiimote/Joy-Con, bateria (DS4/DS5/Xbox), LEDs, rumble.
3. **Remapeamento nos jogos**: driver de controle virtual (avaliar sucessores do ViGEmBus,
   por exemplo VirtualPad ou um driver UMDF próprio) mais HidHide para esconder o físico.
   O perfil passa a aplicar `buttonMap`, zonas mortas e curvas.
4. **Perfis por jogo**: troca automática conforme o processo em primeiro plano.

## 5. Riscos

| Risco | Mitigação |
|---|---|
| Callback do CfgMgr32 numa thread estrangeira | Só envia sinal num canal não bloqueante; nunca chama `CM_Unregister_Notification` de dentro dele |
| Dispositivo ainda não pode ser aberto logo após chegar | Debounce mais nova tentativa na próxima enumeração |
| Controles que trocam de modo (8BitDo: XInput/DInput/Switch) | Cada modo tem PID próprio, então é um perfil separado; a plataforma pode ser sobrescrita |
| Leitura HID exclusiva em alguns dispositivos | O cartão do controle avisa (`tester:status`) e o resto do app segue funcionando |
| Wails v3 exige Go ≥ 1.26 | `GOTOOLCHAIN=auto` baixa a toolchain sozinho |
