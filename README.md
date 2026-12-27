# GPM — Gerenciador de Gamepads

App de bandeja para Windows 10/11. Ele detecta controles USB e Bluetooth, identifica a
plataforma (Xbox, PlayStation, Switch, Wii…) e lembra a configuração de cada dispositivo.
A janela abre sozinha quando um controle conecta ou desconecta.

Arquitetura e fases: [docs/design.md](docs/design.md).

## Requisitos

- Go 1.26+ (com `GOTOOLCHAIN=auto`, um Go mais antigo baixa a versão certa sozinho)
- WebView2 Runtime (já vem no Windows 11)
- Sem cgo, sem Node e sem compilador C

## Build

```powershell
go build -trimpath -ldflags "-H windowsgui -s -w" -o bin/gpm.exe .   # ~12 MB, sem console
go build -o bin/gpm-console.exe .                                    # com console para logs
go test ./...
```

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

Bandeja: **Abrir GPM** · **Iniciar com o Windows** (chave `HKCU\...\Run`, sem admin) · **Sair**.
Fechar a janela não encerra o app.

A janela mostra um **mosaico** com todos os controles conectados, lidos ao vivo ao mesmo tempo, em
**Grade** ou **Linha**. **Mapear botões** abre o painel do controle: mapa de botões, layout, apelido,
zona morta e Sync com a Steam.

Os perfis ficam em `%APPDATA%\GPM\profiles.json`.

**Sync com a Steam** (controles HID): salve o perfil e clique no botão com o ícone da Steam (*Sync*). O GPM grava
o mapa de botões em `Steam\config\config.vdf` (`SDL_GamepadBind`), com backup em
`config.vdf.gpm-original` / `.gpm-bak`. Depois **reinicie a Steam** (menu Steam → Sair); se ela
estiver aberta, o GPM grava de novo assim que ela fechar. Detalhes em `docs/design.md` §3.7.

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
internal/devices        enumeração e notificações (cfgmgr32), tabela VID/PID → plataforma
internal/hid            hid.dll: atributos, capacidades, decodificação de relatórios
internal/tester         leitura ao vivo HID (overlapped) e XInput
internal/profiles       armazenamento JSON atômico
frontend/               HTML/CSS/JS puro, embutido no binário
cmd/gpm-probe           ferramenta de console
assets/brand            logo e ícones (gerados por build.py)
winres/winres.json      ícone do .exe
```
