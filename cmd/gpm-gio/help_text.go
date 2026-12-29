// Generated once from frontend/index.html.
package main

// helpItem is a line of the help: a subtitle, a paragraph, a list item or a button.
type helpItem struct{ kind, text string }

type helpSection struct {
	title string
	items []helpItem
}

var helpSections = []helpSection{
	{"Como o GPM reconhece um controle", []helpItem{
		{"p", "O Windows avisa o GPM quando um controle é conectado ou desconectado. O GPM então descobre qual é o modelo e escolhe como ler os botões."},
		{"h4", "Conexões aceitas"},
		{"li", "*USB*, com cabo ou adaptador sem fio."},
		{"li", "*Bluetooth*, clássico ou LE, com o controle já pareado no Windows."},
		{"h4", "Tipos de controle"},
		{"li", "*XInput:* controles Xbox e compatíveis. O Windows aceita até 4 ao mesmo tempo e não informa o botão Guia/Home."},
		{"li", "*HID:* os demais, como PlayStation, Nintendo, arcades e controles genéricos. O próprio controle descreve seus botões, então modelos desconhecidos costumam funcionar."},
		{"h4", "Plataforma"},
		{"p", "O GPM procura o modelo numa lista de controles conhecidos. Se não achar, usa o fabricante; sem isso, o controle aparece como Xbox (se for XInput) ou Genérico. Controles arcade não são detectados como Arcade: escolha a plataforma em *Configurar → Perfil*."},
		{"h4", "Configuração salva"},
		{"p", "O GPM lembra cada controle pelo modelo e número de série. Controles iguais sem número de série compartilham apelido, cor e mapa de botões. Controles com vários modos, como os da 8BitDo, podem aparecer como um controle diferente em cada modo."},
	}},
	{"Compartilhar e importar perfis", []helpItem{
		{"p", "Em *Configurar → Compartilhar*, leve a configuração de um controle para outro computador ou mande a alguém. Não precisa de conta: o perfil inteiro vai dentro do arquivo, do link ou do QR code."},
		{"li", "*Pelo celular:* aponte a câmera para o QR code, abra o link e use *Enviar link* para mandá-lo ao outro computador."},
		{"li", "*Por arquivo:* salve o `.gpm.json` e copie-o como quiser."},
		{"li", "*Para receber:* clique em *Importar perfil*, na barra lateral, e cole o link ou escolha o arquivo."},
	}},
	{"Privacidade dos perfis", []helpItem{
		{"h4", "O que vai no arquivo, no link e no QR code"},
		{"li", "Modelo do controle, plataforma, cor, layout, mapa de botões, zona morta e inversão do eixo Y."},
		{"li", "*O apelido*, exatamente como você escreveu. Se ele tiver seu nome, troque-o antes de compartilhar. Quem recebe só fica com ele se o controle ainda não tiver um."},
		{"h4", "O que não vai"},
		{"li", "*O número de série*, que identifica o seu controle. Em alguns modelos ele é o endereço Bluetooth."},
		{"li", "As datas em que o controle foi visto."},
		{"h4", "Quem pode abrir um link"},
		{"p", "Qualquer pessoa que o receba, sem senha. O perfil está dentro do próprio link, compactado mas não criptografado. O link não fica em nenhuma lista e o servidor da página não recebe o perfil. Ele também não expira e não pode ser cancelado; se você mudar o perfil depois, o link antigo continua com a versão antiga."},
		{"h4", "O que fica neste computador"},
		{"p", "O arquivo `%APPDATA%\\GPM\\profiles.json` guarda os perfis com o número de série e as datas de uso. Não o envie a ninguém: use *Compartilhar*. As gravações do modo debug também ficam só aqui, com o nome ou apelido do controle e o horário de cada botão."},
		{"p", "Para procurar atualizações, o GPM acessa o GitHub, que vê o seu endereço IP, como em qualquer site. Nenhum dado dos controles é enviado. Para desligar, desmarque *Procurar automaticamente* em *Preferências*."},
		{"p", "Se você ligar o servidor MCP (`gpm-mcp.exe`) a um assistente de IA, ele recebe os perfis completos, inclusive o número de série."},
	}},
	{"Bateria, tempo sem uso e vibração", []helpItem{
		{"h4", "Bateria"},
		{"p", "Cada controle informa de um jeito:"},
		{"li", "*Xbox:* só um nível (vazia, baixa, média ou cheia). Por Bluetooth LE, o Windows costuma informar a porcentagem."},
		{"li", "*DualShock 4 e DualSense:* a porcentagem, em passos de 10%. Por Bluetooth, só aparece depois que algum programa ativa o modo completo do controle, como faz o teste de vibração."},
		{"li", "*Outros:* o GPM ainda não consegue ler."},
		{"h4", "Tempo sem uso"},
		{"p", "Conta desde o último botão ou movimento, enquanto esta janela ou o overlay estiver aberto. *Pelo menos* indica que nada foi apertado desde que o GPM começou a ler, então o tempo real pode ser maior."},
		{"h4", "Quando o controle desliga sozinho"},
		{"p", "Quem decide é o próprio controle, e nenhum deles informa esse tempo ao Windows. Para controles Xbox sem fio o GPM mostra cerca de 15 minutos, o valor mais citado por usuários e sites, mas não confirmado pela Microsoft. Com a bateria fraca pode ser antes. Para os demais, aparece como não informado."},
		{"p", "Com o overlay ligado, o cartão do controle *pisca* quando falta cerca de 1 minuto. Aperte qualquer botão para ele continuar ligado. Só funciona com controles cujo tempo é conhecido."},
		{"h4", "Vibração"},
		{"p", "O teste funciona em controles Xbox e compatíveis (XInput), DualShock 4 e DualSense. Em *Configurar*, teste os dois motores juntos ou um de cada vez: o esquerdo é mais forte e grave, o direito é mais fraco e agudo. Se só um falhar, o defeito deve ser naquele motor. Os motores dos gatilhos do Xbox não são testados."},
		{"p", "No DualShock 4 e no DualSense por Bluetooth, o teste ativa o modo completo do controle. Alguns jogos antigos podem deixar de lê-lo até você desligar e ligar o controle."},
	}},
	{"Meu controle não foi encontrado", []helpItem{
		{"found", ""},
		{"h4", "1. Veja se o Windows reconhece o controle"},
		{"p", "Abra a lista de controles do Windows. Se o seu não estiver lá, o problema está na conexão: siga os passos 2 ou 3. Se estiver, clique em *Procurar novamente* e veja o passo 4."},
		{"controllers", "Abrir controles do Windows"},
		{"h4", "2. Conexão por USB"},
		{"li", "Troque o cabo. Muitos cabos só carregam e não transmitem dados."},
		{"li", "Use outra porta USB, direto no computador, sem hub."},
		{"li", "Se for sem fio com adaptador, confira a bateria e refaça o pareamento com o adaptador."},
		{"h4", "3. Conexão por Bluetooth"},
		{"p", "Coloque o controle em modo de pareamento e adicione-o nas configurações do Windows:"},
		{"li", "*Xbox:* segure o botão de emparelhar, no topo, até o logotipo piscar rápido. Modelos antigos do Xbox One não têm Bluetooth."},
		{"li", "*DualShock 4:* segure Share e PS até a luz piscar."},
		{"li", "*DualSense:* segure Create e PS até a luz piscar."},
		{"li", "*Switch Pro:* segure o botão de sincronizar, no topo."},
		{"li", "*Outros:* consulte o manual do controle."},
		{"p", "Se ele já estava pareado e não conecta, remova-o da lista do Windows e pareie de novo."},
		{"bluetooth", "Abrir configurações de Bluetooth"},
		{"h4", "4. O Windows reconhece, mas o GPM não"},
		{"li", "Alguns controles têm um modo que imita teclado ou mouse. Troque para o modo XInput, DirectInput ou PC."},
		{"li", "Programas como HidHide e DS4Windows podem esconder o controle dos outros aplicativos. Feche-os ou libere o GPM neles."},
		{"li", "Desconecte e conecte o controle de novo."},
		{"h4", "5. O controle aparece, mas os botões não respondem"},
		{"li", "*Wii Remote e Joy-Con por Bluetooth:* são identificados, mas o GPM ainda não lê todos os botões."},
		{"li", "*Vários controles Xbox:* o cartão pode estar com o slot de outro controle. Troque o slot no próprio cartão."},
		{"li", "*Aviso de uso exclusivo:* outro programa está usando o controle. Feche-o; o GPM tenta de novo sozinho."},
		{"li", "*Botão errado no desenho:* ajuste em *Configurar → Mapa de botões*."},
		{"li", "*Só alguns botões falham:* em *Preferências*, ligue o overlay e o *Modo debug* para gravar os botões e ver o resumo de possíveis defeitos."},
	}},
}

// helpNotFound is the section about controllers that do not show up.
const helpNotFound = 4
