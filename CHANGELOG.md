# Changelog

As mudanças importantes do GPM ficam registradas aqui. O formato segue o
[Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) e as versões seguem o
[Versionamento Semântico](https://semver.org/lang/pt-BR/).

## [Não lançado]

## [1.1.0] - 2026-12-30

### Adicionado

- Desenhos do DualShock 4 (PlayStation 4) e do iPega SW023. Os controles de PlayStation 4 da Sony passam a usar o
  desenho novo sozinhos; o do iPega é escolhido em **Configurar**, no campo **Layout**.

### Alterado

- Os desenhos de Xbox, PlayStation 5, Switch Pro, Wii Remote, GameCube e do controle genérico foram refeitos, com
  formato e posição dos botões mais próximos dos controles reais.

## [1.0.0] - 2026-12-28

### Adicionado

- Pacote para a Microsoft Store, que assina e atualiza o GPM. Na primeira vez, ele copia os perfis da versão
  portátil; depois, cada versão guarda os seus. O `gpm-mcp.exe` vem junto.

## [0.2.0] - 2026-12-28

### Adicionado

- Servidor MCP (`gpm-mcp.exe`), por stdio ou HTTP streamable: controles, perfis, leitura ao vivo,
  gravação de botões, preferências e Sync com a Steam para assistentes de IA.
- Compartilhamento de perfis sem conta: arquivo `.gpm.json`, link, código ou QR code para levar o perfil
  pelo celular. **Importar perfil** aceita todos eles e avisa se o perfil é de outro modelo.
- Teste de vibração, com os dois motores ou um de cada vez, em controles XInput, DualShock 4 e DualSense.
- Bateria, tempo sem uso e tempo usual até o controle desligar sozinho. No overlay, o controle pisca quando falta
  cerca de 1 minuto.
- Atualização pelo próprio app, em **Preferências**. A busca é automática (dá para desligar), mas nada é instalado sem
  você pedir. Só versões assinadas pelo autor são aceitas.
- Ajuda sobre privacidade dos perfis compartilhados, bateria e vibração.
- Opções para ocultar o painel lateral e a barra de título do Windows. Os botões de cada um passam para o topo do GPM.

### Corrigido

- DualShock 4 e DualSense por Bluetooth deixavam de ser lidos depois que outro programa, como a Steam,
  ativava o modo completo do controle.
- Depois de esquecer um controle conectado, salvar de novo gravava um perfil sem modelo nem nome.

### Alterado

- O desenho de cada controle usa sempre a cor dele, mais viva, inclusive a cor padrão da plataforma. Dá para voltar ao
  desenho cinza em **Preferências**.
- Os ajustes saíram do menu lateral para um painel, aberto por **Preferências**.
- Os controles desconectados aparecem na grade/linha, depois dos conectados. Em **Preferências** dá para
  voltar a mostrá-los no menu lateral.
- O `profiles.json` pode ser usado por mais de um processo ao mesmo tempo, e o app aplica na hora o que
  outro processo mudar.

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

[1.1.0]: https://github.com/jcezardasilva/gpm/compare/54d3f24...v1.1.0
[1.0.0]: https://github.com/jcezardasilva/gpm/compare/v0.2.0...54d3f24
[0.2.0]: https://github.com/jcezardasilva/gpm/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/jcezardasilva/gpm/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/jcezardasilva/gpm/releases/tag/v0.1.0
