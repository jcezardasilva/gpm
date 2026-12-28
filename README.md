# GPM — Gerenciador de Gamepads

App de bandeja para Windows 10/11. Ele detecta controles USB e Bluetooth, identifica a
plataforma (Xbox, PlayStation, Switch, Wii…) e lembra a configuração de cada dispositivo.
A janela abre sozinha quando um controle conecta ou desconecta.

Arquitetura e fases: [docs/design.md](docs/design.md).

## Download

Baixe o `gpm.exe` na página de [releases](https://github.com/jcezardasilva/gpm/releases). Não precisa
instalar. Em **Preferências**, o GPM avisa quando há uma versão nova e se atualiza quando você pedir (a partir da
versão 0.2.0). O `gpm-mcp.exe` é atualizado à mão. O que mudou em cada versão está no [CHANGELOG.md](CHANGELOG.md).

## Requisitos para compilar

- Go 1.26+ (com `GOTOOLCHAIN=auto`, um Go mais antigo baixa a versão certa sozinho)
- WebView2 Runtime (já vem no Windows 11)
- Sem cgo, sem Node e sem compilador C

## Build

```powershell
go build -trimpath -ldflags "-H windowsgui -s -w" -o bin/gpm.exe .   # ~12 MB, sem console
go build -o bin/gpm-console.exe .                                    # com console para logs
go build -trimpath -ldflags "-s -w" -o bin/gpm-mcp.exe ./cmd/gpm-mcp # servidor MCP
go test ./...
```

Essas compilações são "de desenvolvimento" e não procuram atualizações. Para publicar uma versão, passe a seção
`[Não lançado]` do CHANGELOG para `[X.Y.Z] - data` e envie a tag `vX.Y.Z`: o GitHub Actions testa, compila, assina e
publica. Antes da primeira vez, crie o segredo `GPM_SIGNING_KEY` (veja 3.10 em [docs/design.md](docs/design.md)).

Para o pacote da Microsoft Store, preencha `msix/store.json` com os dados do Partner Center e rode
`msix\build.ps1 -Version X.Y.Z` (requer o Windows SDK) ou o workflow *Store package* no GitHub. Detalhes em
[docs/design.md](docs/design.md), seção 3.11.

O ícone do `.exe` vem de `rsrc_windows_amd64.syso`. Para mudar a marca, edite `assets/brand/build.py` e rode:

```powershell
python assets/brand/build.py
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64
```

## Uso

```powershell
bin\gpm.exe          # só bandeja; abre ao conectar um controle
bin\gpm.exe --show   # abre a janela já no início
```

Bandeja: **Abrir GPM** · **Overlay na tela** · **Modo debug** · **Iniciar com o Windows** (chave `HKCU\...\Run`, sem admin) · **Sair**.
Fechar a janela não encerra o app.

A janela mostra um **mosaico** com todos os controles conectados, lidos ao vivo ao mesmo tempo, em
**Grade** ou **Linha**. **Configurar** abre o painel do controle: mapa de botões, layout, apelido,
zona morta e Sync com a Steam.

Os perfis ficam em `%APPDATA%\GPM\profiles.json`. Cada perfil pode ter uma **cor** própria, usada no
mosaico e no overlay.

**Preferências** (botão no menu lateral): overlay, modo debug, abertura da janela, início com o Windows e onde
mostrar os controles **desconectados**: na grade/linha (padrão) ou no menu lateral. Também dá para desligar a **cor no desenho**
dos controles, **ocultar o painel lateral** e **ocultar a barra de
título do Windows**; os botões passam para uma barra no topo do GPM.

**Ajuda**: na barra lateral, explica como os controles são reconhecidos. *Meu controle não foi
encontrado* leva ao guia de solução de problemas.

**Compartilhar perfis** (sem conta): em **Configurar → Compartilhar**, exporte o perfil para um arquivo
`.gpm.json`, copie um link ou leia o QR code com o celular e mande o link para outro computador. Lá, use
**Importar perfil**. O perfil vai dentro do próprio link; o número de série do controle não é incluído.

**Bateria e vibração**: o cartão mostra a bateria e há quanto tempo o controle está sem uso. Em **Configurar**,
teste os motores juntos ou um de cada vez (XInput, DualShock 4 e DualSense). O tempo até desligar sozinho é o
valor usual do modelo, porque nenhum controle o informa.

**Overlay**: mostra num canto da tela os controles conectados, sem receber cliques nem foco. Não
aparece sobre jogos em tela cheia exclusiva; use janela sem bordas.

Em partidas locais, desligue **Mostrar botões apertados** para que ninguém veja o que o adversário
aperta; o log do modo debug também some do overlay, mas a gravação continua.

**Modo debug** (com o overlay ligado): grava cada botão apertado em `%APPDATA%\GPM\logs`, num CSV que
abre no Excel, e um resumo em `.txt`. Aponta possível mau contato (o botão solta e volta em até
20 ms), toques com menos de 10 ms, botões presos e botões sem nenhum registro.

**Sync com a Steam** (controles HID): salve o perfil e clique no botão com o ícone da Steam (*Sync*). O GPM grava
o mapa de botões em `Steam\config\config.vdf` (`SDL_GamepadBind`), com backup em
`config.vdf.gpm-original` / `.gpm-bak`. Depois **reinicie a Steam** (menu Steam → Sair); se ela
estiver aberta, o GPM grava de novo assim que ela fechar. Detalhes em `docs/design.md` §3.7.

## Servidor MCP

O `gpm-mcp.exe` expõe o GPM a assistentes de IA pelo
[Model Context Protocol](https://modelcontextprotocol.io). Funciona com ou sem o app aberto: os dois
usam o mesmo `profiles.json`, e o app aplica em até um segundo o que mudar por aqui. Atualize os dois
juntos, porque o `gpm.exe` 0.1.1 e anteriores não enxerga essas mudanças e pode sobrescrevê-las.

**stdio** (o cliente inicia o processo). No Claude Code:

```powershell
claude mcp add gpm -- C:\caminho\gpm-mcp.exe
```

Na versão da Microsoft Store, o servidor já vem instalado em
`%LOCALAPPDATA%\Microsoft\WindowsApps\gpm-mcp.exe`. Use esse, porque um `gpm-mcp.exe` baixado à parte enxerga só os
perfis da versão portátil.

Em clientes configurados por JSON:

```json
{ "mcpServers": { "gpm": { "command": "C:\\caminho\\gpm-mcp.exe" } } }
```

**HTTP streamable** (o servidor fica aberto e atende vários clientes; Ctrl+C encerra):

```powershell
bin\gpm-mcp.exe -http 127.0.0.1:8765
claude mcp add --transport http gpm http://127.0.0.1:8765/mcp
```

Com a variável `GPM_MCP_TOKEN` definida, o HTTP exige `Authorization: Bearer <token>`. Ela é
obrigatória para escutar fora de `127.0.0.1`. O tráfego não é cifrado: em rede, use atrás de um proxy
com TLS.

| Ferramenta | O que faz |
|---|---|
| `list_devices`, `list_profiles`, `list_platforms` | Controles conectados, perfis salvos, plataformas e botões lógicos |
| `update_profile`, `forget_profile` | Edita (só os campos enviados) ou apaga um perfil |
| `export_profile`, `import_profile` | Gera ou aplica um perfil compartilhado (link, código ou arquivo) |
| `read_input` | Lê um controle por até 30 s: botões apertados e movimento dos eixos |
| `get_power`, `vibrate` | Mostra a bateria dos controles; faz um controle vibrar |
| `start_recording`, `stop_recording` | Grava os botões e resume possíveis defeitos, sem precisar do overlay |
| `get_settings`, `update_settings` | Abertura automática da janela e overlay |
| `steam_status`, `steam_preview`, `steam_apply` | Sync com a Steam |

Início com o Windows, abertura de janelas e troca do slot XInput do app só existem no app.

## Diagnóstico

```powershell
go run ./cmd/gpm-probe                 # lista os controles presentes
go run ./cmd/gpm-probe -read 5s        # entrada ao vivo do primeiro controle
go run ./cmd/gpm-probe -watch          # mostra conexões e desconexões
go run ./cmd/gpm-probe -steam          # mostra o mapeamento que iria para a Steam (só leitura)
```

## Estrutura

```
main.go                 bandeja, janela, ciclo de vida
service.go              GPMService: API para a UI (main.GPMService.*)
internal/core           operações comuns ao app e ao servidor MCP
internal/mcpserver      ferramentas MCP e transporte HTTP
internal/devices        enumeração e notificações (cfgmgr32), tabela VID/PID → plataforma
internal/hid            hid.dll: atributos, capacidades, decodificação de relatórios
internal/tester         leitura ao vivo HID (overlapped) e XInput
internal/inputlog       gravação dos botões e detecção de falhas (modo debug)
overlay.go              janela de overlay e modo debug
internal/share          perfil compartilhado: arquivo, código, link e QR code
internal/profiles       armazenamento JSON atômico
frontend/               HTML/CSS/JS puro, embutido no binário
cmd/gpm-probe           ferramenta de console
cmd/gpm-mcp             servidor MCP (stdio e HTTP streamable)
docs/p                  página que abre perfis compartilhados (GitHub Pages)
assets/brand            logo e ícones (gerados por build.py)
winres/winres.json      ícone do .exe
```
