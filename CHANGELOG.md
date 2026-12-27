# Changelog

As mudanças importantes do GPM ficam registradas aqui. O formato segue o
[Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) e as versões seguem o
[Versionamento Semântico](https://semver.org/lang/pt-BR/).

## [0.1.1] - 2026-12-27

### Corrigido

- O overlay tinha um fundo branco que cobria parte da tela; agora só os cartões aparecem.

## [0.1.0] - 2026-12-27

Primeira versão publicada.

### Adicionado

- Detecção de controles por USB e Bluetooth (HID e XInput) e identificação da plataforma: Xbox,
  PlayStation, Switch, Wii, GameCube, Steam e genéricos.
- Mosaico com todos os controles conectados, lidos ao vivo ao mesmo tempo, em grade ou linha.
- Perfil por controle: apelido, plataforma, cor, layout do desenho, mapa de botões, zona morta e
  inversão do eixo Y.
- Overlay transparente com os controles conectados, em qualquer canto da tela, sem receber cliques
  nem foco. A exibição dos botões apertados pode ser desligada em partidas locais.
- Modo debug: grava os botões apertados em CSV e gera um resumo com possíveis falhas (mau contato,
  toque curto demais, botão preso ou sem registro).
- Escolha do slot XInput de cada controle Xbox, com troca entre controles.
- Sincronização do mapa de botões com a Steam para controles HID.
- Seção de ajuda, com guia para quando o controle não é encontrado.
- Ícone na bandeja, início com o Windows e abertura da janela ao conectar um controle.

### Limitações conhecidas

- O mapa de botões não é aplicado aos jogos, exceto pela sincronização com a Steam.
- O overlay não aparece sobre jogos em tela cheia exclusiva.
- Wii Remote e Joy-Con por Bluetooth são identificados, mas a leitura é incompleta.
- Controles iguais sem número de série compartilham o mesmo perfil.

[0.1.1]: https://github.com/jcezardasilva/gpm/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/jcezardasilva/gpm/releases/tag/v0.1.0
