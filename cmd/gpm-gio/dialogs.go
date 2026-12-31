package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"maps"
	"math"
	"os"
	"slices"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"gpm/internal/core"
	"gpm/internal/inputlog"
	"gpm/internal/profiles"
	"gpm/internal/share"
)

type settingsFile = profiles.Settings

func dp(v int) unit.Dp { return unit.Dp(v) }

// ---- help -------------------------------------------------------------------

func (u *UI) layoutHelp(gtx C, margin layout.Inset) {
	items := []W{
		func(gtx C) D {
			return layout.W.Layout(gtx, u.button(btn{key: "help/back", text: "← Todos os controles", small: true, ghost: true, plain: true,
				on: func() { u.closePanel(nil) }}))
		},
		u.label("Ajuda", txt{size: 22, bold: true}),
	}
	for _, s := range helpSections {
		items = append(items, func(gtx C) D {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(720))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return box{bg: cCard, line: cLine, radius: 12, inset: pads(18, 20)}.layout(gtx, func(gtx C) D {
				kids := []W{u.label(s.title, txt{size: 16, bold: true})}
				for _, it := range s.items {
					kids = append(kids, u.helpItem(it))
				}
				return col(gtx, 0, kids...)
			})
		})
	}
	u.scroll("help", margin, 16, items...)(gtx)
}

func (u *UI) helpItem(it helpItem) W {
	in := func(top, left, bottom int, w W) W {
		return func(gtx C) D {
			return layout.Inset{Top: dp(top), Left: dp(left), Bottom: dp(bottom)}.Layout(gtx, w)
		}
	}
	switch it.kind {
	case "h4":
		return in(16, 0, 2, u.label(it.text, txt{bold: true}))
	case "p":
		return in(4, 0, 4, u.rich(it.text, txt{}))
	case "li":
		return in(2, 6, 2, func(gtx C) D {
			return rowAlign(gtx, 9, layout.Start, in(9, 0, 0, dot(5, cText)), flex{u.rich(it.text, txt{})})
		})
	case "found":
		names := make([]string, len(u.devices))
		for i, d := range u.devices {
			names[i] = displayName(d)
		}
		found := strings.Join(names, ", ")
		if found == "" {
			found = "nenhum controle"
		}
		return in(12, 0, 0, func(gtx C) D {
			return box{bg: cBg, radius: 8, inset: pads(8, 14)}.layout(gtx, func(gtx C) D {
				return row(gtx, 16, flex{func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.rich("Conectados agora: *"+strings.NewReplacer("*", "", "`", "").Replace(found)+"*", txt{})(gtx)
				}}, u.button(btn{key: "help/rescan", text: "Procurar novamente", primary: true, on: u.rescan}))
			})
		})
	}
	return in(6, 0, 0, u.button(btn{key: "help/" + it.kind, text: it.text, small: true, on: func() {
		u.try("Não foi possível abrir", openTool(it.kind))
	}}))
}

// ---- preferences ------------------------------------------------------------

func (u *UI) drawer(gtx C) {
	size := image.Pt(min(gtx.Dp(360), gtx.Constraints.Max.X*92/100), gtx.Constraints.Max.Y)
	defer op.Offset(image.Pt(gtx.Constraints.Max.X-size.X, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(size)
	paint.FillShape(gtx.Ops, cPanel, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, cLine, clip.Rect{Max: image.Pt(gtx.Dp(1), size.Y)}.Op())
	block(gtx, &u.prefs, size)

	s := u.settings
	section := func(title string, kids ...W) W {
		return func(gtx C) D { return col(gtx, 12, append([]W{u.h3(title)}, kids...)...) }
	}
	set := func(f func(bool) error) func(bool) {
		return func(on bool) { u.try("Não foi possível alterar", f(on)) }
	}
	place := "mosaic"
	if u.offlineInMenu() {
		place = "menu"
	}
	controls := []W{u.field("Mostrar os desconectados", func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return u.segmented("offline/", []option{{"mosaic", "Na grade/linha"}, {"menu", "No menu lateral"}}, place, true, u.look.NoSidebar,
			func(v string) { u.look.OfflineMenu = v == "menu"; u.saveLook() })(gtx)
	})}
	if u.look.NoSidebar {
		controls = append(controls, u.hint("Com o painel lateral oculto, eles ficam sempre na grade/linha."))
	}
	overlay := []W{u.toggle("opt/overlay", "Overlay na tela", s.Overlay, false, set(u.b.setOverlay))}
	if s.Overlay {
		overlay = append(overlay, func(gtx C) D {
			m := op.Record(gtx.Ops)
			d := layout.Inset{Left: 14}.Layout(gtx, func(gtx C) D {
				return col(gtx, 10, u.field("Posição", func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.dropdown("opt/corner", []option{{"top-left", "Superior esquerda"}, {"top-right", "Superior direita"},
						{"bottom-left", "Inferior esquerda"}, {"bottom-right", "Inferior direita"}}, s.Corner, true, "", func(v string) {
						u.try("Não foi possível alterar", u.b.change(func(p *settingsFile) { p.OverlayCorner = v }))
					})(gtx)
				}),
					u.toggle("opt/inputs", "Mostrar botões apertados", s.OverlayInputs, false, set(func(on bool) error {
						return u.b.change(func(p *settingsFile) { p.OverlayHideInputs = !on })
					})),
					u.hint("Desligue em partidas locais para ninguém ver o que o adversário aperta."),
					u.toggle("opt/debug", "Modo debug (gravar botões)", s.Debug, false, set(u.b.setDebug)),
					u.hint("Grava num arquivo cada botão apertado e aponta possíveis falhas."),
					u.button(btn{key: "opt/logs", text: "Abrir pasta de logs", small: true, ghost: true, on: u.openLogs}))
			})
			call := m.Stop()
			paint.FillShape(gtx.Ops, cLine, clip.Rect{Max: image.Pt(gtx.Dp(2), d.Size.Y)}.Op())
			call.Add(gtx.Ops)
			return d
		})
	}
	u.scroll("prefs", layout.UniformInset(20), 22,
		func(gtx C) D {
			return row(gtx, 0, flex{func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.text(gtx, "Preferências", txt{size: 18, bold: true})
			}}, u.iconButton("prefs/close", "✕", "Fechar", func() { u.prefs = false }))
		},
		section("Controles", controls...),
		section("Aparência",
			u.toggle("opt/colors", "Colorir o desenho dos controles", s.ColorDrawings, false, set(func(on bool) error {
				return u.b.change(func(p *settingsFile) { p.PlainDrawings = !on })
			})),
			u.hint("Usa a cor escolhida em cada controle, também no overlay. Sem uma cor escolhida, vale a da plataforma."),
			u.toggle("opt/sidebar", "Ocultar o painel lateral", u.look.NoSidebar, false, func(on bool) { u.look.NoSidebar = on; u.saveLook() }),
			u.hint("Os controles ficam só na grade/linha e os botões vão para o topo."),
			u.toggle("opt/titlebar", "Ocultar a barra de título do Windows", s.CustomTitleBar, false, set(func(on bool) error {
				return u.b.change(func(p *settingsFile) { p.CustomTitleBar = on })
			})),
			u.hint("Minimizar, maximizar e fechar passam para o topo do GPM.")),
		section("Overlay", overlay...),
		section("Aplicativo",
			u.toggle("opt/popup", "Abrir janela ao conectar", s.Popup, false, set(func(on bool) error {
				return u.b.change(func(p *settingsFile) { p.PopupOnChange = on })
			})),
			u.toggle("opt/autostart", "Iniciar com o Windows", s.Autostart, false, set(u.b.setAutostart))),
		section("Atualizações",
			func(gtx C) D {
				return row(gtx, 8, flex{func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.text(gtx, "Versão experimental (Gio)", txt{})
				}}, u.button(btn{key: "up/check", text: "Procurar agora", small: true, ghost: true, off: true}))
			},
			u.hint("As atualizações só funcionam nas versões publicadas."),
			u.toggle("opt/update", "Procurar automaticamente", s.AutoUpdate, true, nil)),
	)(gtx)
}

func (u *UI) openLogs() { u.try("Não foi possível abrir a pasta", openTool("logs")) }

// ---- dialogs ----------------------------------------------------------------

// show opens a dialog in place of the current one.
func (u *UI) show(content func() []W, buttons ...W) {
	u.list("dialog").Position = layout.Position{}
	u.onEscape = u.closeDialog
	u.dialog = func(gtx C) D {
		return u.scroll("dialog", layout.UniformInset(20), 0, func(gtx C) D {
			kids := append(content(), func(gtx C) D {
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx C) D {
					return layout.E.Layout(gtx, func(gtx C) D { return wrap(gtx, 8, 8, buttons...) })
				})
			})
			return col(gtx, 10, kids...)
		})(gtx)
	}
}

func (u *UI) closeDialog() { u.dialog, u.onEscape = nil, nil }

func (u *UI) layoutDialog(gtx C) {
	full := gtx.Constraints.Max
	w := min(gtx.Dp(640), full.X*92/100)
	gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, full.Y*88/100)}
	m := op.Record(gtx.Ops)
	d := u.dialog(gtx)
	call := m.Stop()
	defer op.Offset(full.Sub(d.Size).Div(2)).Push(gtx.Ops).Pop()
	block(gtx, &u.dialog, d.Size)
	box{bg: cCard, line: cLine, radius: 12}.paint(gtx, d.Size)
	call.Add(gtx.Ops)
}

func (u *UI) para(s string) W  { return u.label(s, txt{size: 13}) }
func (u *UI) title(s string) W { return u.label(s, txt{size: 16, bold: true}) }

func (u *UI) cancel(key, text string) W {
	return u.button(btn{key: key, text: text, ghost: true, on: u.closeDialog})
}

func (u *UI) confirm(question, yes string, on func()) {
	u.show(func() []W { return []W{u.title(question)} },
		u.cancel("confirm/no", "Cancelar"),
		u.button(btn{key: "confirm/yes", text: yes, primary: true, on: func() { u.closeDialog(); on() }}))
}

func (u *UI) code(s string) W {
	return func(gtx C) D {
		return box{bg: cBg, line: cLine, radius: 8, inset: pads(8, 10)}.layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.text(gtx, s, txt{size: 11, mono: true, anywhere: true})
		})
	}
}

func (u *UI) warnings(list []string) []W {
	out := make([]W, len(list))
	for i, s := range list {
		out[i] = u.label("• "+s, txt{size: 12, c: cWarn})
	}
	return out
}

// ---- Steam ------------------------------------------------------------------

func (u *UI) openSteam() {
	d := *u.current()
	u.run(func() func() {
		pv, err := u.b.steamPreview(d.ID)
		return func() {
			if err != nil {
				u.fail("Não é possível sincronizar com a Steam", err)
				return
			}
			if !pv.Status.Found {
				u.toast("Steam não encontrada", pv.Status.Error, true)
				return
			}
			u.showSteam(d, pv)
		}
	})
}

func (u *UI) showSteam(d core.DeviceView, pv core.SteamPreview) {
	u.show(func() []W {
		kids := []W{
			u.title(fmt.Sprintf("Sincronizar \"%s\" com a Steam", displayName(d))),
			u.para("O GPM vai gravar o mapa de botões salvo deste controle na configuração de controles genéricos da Steam (config.vdf). Uma cópia de segurança do arquivo é feita antes."),
			u.label("Mapeamento gerado:", txt{size: 13, c: cMuted}), u.code(pv.Line),
		}
		if pv.Current != "" {
			kids = append(kids, u.label("Mapeamento atual na Steam (será substituído):", txt{size: 13, c: cMuted}), u.code(pv.Current))
		}
		kids = append(kids, u.warnings(pv.Warnings)...)
		return append(kids, u.label(pv.Status.Dir, txt{size: 12, mono: true, c: cMuted}))
	}, u.cancel("steam/no", "Cancelar"), u.button(btn{key: "steam/yes", text: "Sincronizar", primary: true, on: func() {
		u.run(func() func() {
			res, err := u.b.steamApply(d.ID)
			return func() {
				if err != nil {
					u.fail("Erro ao sincronizar com a Steam", err)
					return
				}
				u.steamDone(res)
			}
		})
	}}))
}

func (u *UI) steamDone(res core.SteamResult) {
	// Steam only reads its controller mappings at startup.
	how := "A Steam está fechada: o novo mapeamento será carregado quando você abri-la."
	if res.SteamRunning {
		how = "Feche a Steam pelo menu Steam → Sair (fechar a janela apenas a minimiza para a bandeja) e abra-a de novo. Assim que ela fechar, o GPM grava o mapeamento outra vez, para que a Steam não o sobrescreva ao sair."
	}
	u.show(func() []W {
		kids := append([]W{u.title("Mapeamento sincronizado"), func(gtx C) D {
			return box{bg: alpha(cWhite, .03), line: cWarn, radius: 6, inset: pads(10, 12)}.layout(gtx, func(gtx C) D {
				return col(gtx, 4, u.h3("Reinicie a Steam para atualizar o mapeamento."), u.para(how))
			})
		}}, u.warnings(res.Warnings)...)
		return append(kids, u.hint("No jogo, deixe o Steam Input ativado (Propriedades → Controle) e, nas configurações de Controle da Steam, ative o suporte a controles genéricos."))
	}, u.button(btn{key: "steam/ok", text: "Entendi", primary: true, on: u.closeDialog}))
}

// ---- sharing ----------------------------------------------------------------

func (u *UI) copy(s, what string) {
	u.copied = s
	u.toast("Copiado", what, false)
}

// openShare shares what is on screen, saved or not.
func (u *UI) openShare() {
	p := u.draft
	p.ButtonMap = maps.Clone(p.ButtonMap)
	code, err := share.From(p).Code()
	if err != nil {
		u.fail("Não foi possível compartilhar", err)
		return
	}
	link := share.Link(code)
	var qr *paint.ImageOp
	if data, err := share.QR(link); err == nil {
		if img, err := png.Decode(bytes.NewReader(data)); err == nil {
			o := paint.NewImageOp(img)
			o.Filter = paint.FilterNearest
			qr = &o
		}
	}
	owner := u.owner
	u.show(func() []W {
		options := func(gtx C) D {
			return col(gtx, 8,
				u.para("Aponte a câmera do celular para o QR code e mande o link para o outro computador. Ou use uma destas opções:"),
				u.button(btn{key: "share/link", text: "Copiar link", on: func() { u.copy(link, "Link do perfil") }}),
				u.button(btn{key: "share/code", text: "Copiar código", on: func() { u.copy(code, "Código do perfil") }}),
				u.button(btn{key: "share/file", text: "Salvar arquivo…", on: func() {
					u.run(func() func() {
						path, err := exportProfile(owner, p)
						return func() {
							if err != nil {
								u.fail("Erro ao exportar", err)
							} else if path != "" {
								u.toast("Perfil exportado", path, false)
							}
						}
					})
				}}))
		}
		image := u.label("Este perfil é grande demais para um QR code. Use o link ou o arquivo.", txt{size: 13, c: cMuted})
		if qr != nil {
			image = func(gtx C) D { return drawQR(gtx, *qr) }
		}
		body := func(gtx C) D { return rowAlign(gtx, 20, layout.Start, image, flex{options}) }
		if float32(u.size.X)/u.pxPerDp() <= 560 {
			body = func(gtx C) D { return col(gtx, 20, image, options) }
		}
		return []W{u.title(fmt.Sprintf("Compartilhar \"%s\"", profileName(p))), body,
			u.hint("Vão o apelido, a aparência, o mapa de botões e os ajustes. O número de série não vai. O perfil fica dentro do próprio link: nada é guardado na internet.")}
	}, u.button(btn{key: "share/close", text: "Fechar", primary: true, on: u.closeDialog}))
}

// drawQR keeps every module with a whole number of pixels, or cameras fail.
func drawQR(gtx C, img paint.ImageOp) D {
	s := max(1, int(math.Round(float64(gtx.Metric.PxPerDp))))
	size := img.Size().Mul(s)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(8)).Push(gtx.Ops).Pop()
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(float32(s), float32(s)))).Push(gtx.Ops).Pop()
	img.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	return D{Size: size}
}

func (u *UI) openImport() {
	edit := new(widget.Editor)
	problem := ""
	read := func(data string) {
		p, err := core.ReadShared(data)
		if err != nil {
			problem = err.Error()
			return
		}
		u.chooseTarget(data, p)
	}
	u.show(func() []W {
		kids := []W{u.title("Importar perfil"), u.input(edit, "Cole aqui o link ou o código do perfil", true, 80, nil)}
		if problem != "" {
			kids = append(kids, u.label(problem, txt{size: 13, c: cErr}))
		}
		return kids
	}, u.button(btn{key: "import/file", text: "Escolher arquivo…", on: func() {
		owner := u.owner
		u.run(func() func() {
			path := pickFile(owner, false, "")
			if path == "" {
				return nil
			}
			fi, err := os.Stat(path)
			var data []byte
			if err == nil && fi.Size() > 65536 {
				err = fmt.Errorf("isto não é um perfil do GPM")
			}
			if err == nil {
				data, err = os.ReadFile(path)
			}
			return func() {
				if err != nil {
					problem = err.Error()
					return
				}
				read(string(data))
			}
		})
	}}), u.cancel("import/no", "Cancelar"),
		u.button(btn{key: "import/next", text: "Continuar", primary: true, on: func() { read(edit.Text()) }}))
	u.focus = edit
}

type target struct {
	key, label  string
	same, fresh bool
}

// importTargets lists what can receive a shared profile, the same model first.
func (u *UI) importTargets(p share.Profile) (out []target) {
	model := p.ModelKey()
	has := func(key string) bool { return slices.ContainsFunc(out, func(t target) bool { return t.key == key }) }
	for _, same := range []bool{true, false} {
		for _, d := range u.devices {
			if (d.ModelKey() == model) == same && !has(d.Key) {
				note := " (conectado)"
				if !same {
					note = " (conectado, outro modelo)"
				}
				out = append(out, target{d.Key, displayName(d) + note, same, false})
			}
		}
	}
	for _, k := range u.profiles {
		if k.VID+":"+k.PID == model && !has(k.Key) {
			out = append(out, target{k.Key, profileName(k) + " (salvo)", true, false})
		}
	}
	if !has(model) {
		out = append(out, target{model, fmt.Sprintf("Próximos controles deste modelo (%s)", p.Name), true, true})
	}
	return out
}

// chooseTarget shows what was received and asks which controller gets it.
func (u *UI) chooseTarget(data string, p share.Profile) {
	targets := u.importTargets(p)
	chosen := targets[slices.IndexFunc(targets, func(t target) bool { return t.same })]
	if d := u.current(); d != nil {
		for _, t := range targets {
			if t.same && t.key == d.Key {
				chosen = t
			}
		}
	}
	opts := make([]option, len(targets))
	for i, t := range targets {
		opts[i] = option{t.key, t.label}
	}
	facts := [][2]string{}
	if p.Alias != "" {
		facts = append(facts, [2]string{"Apelido", p.Alias})
	}
	buttons, dead := "padrão", fmt.Sprintf("%.0f%%", p.Deadzone*100)
	if n := len(p.ButtonMap); n > 0 {
		buttons = fmt.Sprint(n)
	}
	if p.InvertY {
		dead += ", eixo Y invertido"
	}
	facts = append(facts, [2]string{"Controle", fmt.Sprintf("%s (%s)", p.Name, p.ModelKey())},
		[2]string{"Plataforma", platformOf(p.Platform).Name}, [2]string{"Botões mapeados", buttons}, [2]string{"Zona morta", dead})

	u.show(func() []W {
		note := u.hint("A configuração atual deste controle será substituída. Se ele já tem apelido, o apelido fica.")
		if chosen.fresh {
			note = u.hint("Um controle deste modelo que ainda não tenha perfil vai começar com esta configuração.")
		} else if !chosen.same {
			note = u.label("Atenção: o perfil é de outro modelo. Os botões podem ficar trocados. A configuração atual será substituída.", txt{size: 13, c: cErr})
		}
		return []W{u.title("Importar perfil"), u.facts(facts),
			u.field("Aplicar em", func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.dropdown("import/target", opts, chosen.key, false, "", func(v string) {
					chosen = targets[slices.IndexFunc(targets, func(t target) bool { return t.key == v })]
				})(gtx)
			}), note}
	}, u.button(btn{key: "import/back", text: "Voltar", ghost: true, on: u.openImport}),
		u.button(btn{key: "import/apply", text: "Importar", primary: true, on: func() {
			saved, err := u.b.importProfile(chosen.key, data)
			if err != nil {
				u.fail("Erro ao importar", err)
				return
			}
			if d := u.current(); d != nil && d.Key == chosen.key {
				u.dirty = false // the draft was replaced
			}
			u.closeDialog()
			u.reload()
			u.toast("Perfil importado", profileName(saved), false)
		}}))
}

// ---- debug mode report ------------------------------------------------------

func inputProblems(i inputlog.InputStats) string {
	var out []string
	if i.Bounces > 0 {
		out = append(out, fmt.Sprintf("possível mau contato (%d×)", i.Bounces))
	}
	if i.Short > 0 {
		out = append(out, fmt.Sprintf("toque curto demais (%d×)", i.Short))
	}
	if i.Held {
		out = append(out, "ainda pressionado no fim")
	}
	return strings.Join(out, ", ")
}

func (u *UI) showSummary(sum inputlog.Summary) {
	cells := func(c [4]W) W {
		return func(gtx C) D {
			return pads(5, 8).Layout(gtx, func(gtx C) D {
				var kids []layout.FlexChild
				for i, weight := range []float32{.3, .15, .25, .3} {
					kids = append(kids, layout.Flexed(weight, func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return c[i](gtx)
					}))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
			})
		}
	}
	head := func(s string) W { return u.label(s, txt{size: 11, bold: true, upper: true, c: cMuted}) }
	u.show(func() []W {
		kids := []W{u.title("Resumo da gravação"), u.label(fmt.Sprintf("%d s gravados.", sum.Seconds), txt{size: 13, c: cMuted})}
		if sum.Error != "" {
			kids = append(kids, u.label("O log pode estar incompleto: "+sum.Error, txt{size: 13, c: cErr}))
		}
		for _, d := range sum.Devices {
			kids = append(kids, u.h3(d.Name))
			if len(d.Inputs) == 0 {
				kids = append(kids, u.label("Nenhum botão registrado.", txt{size: 13, c: cMuted}))
			} else {
				rows := []W{cells([4]W{head("Entrada"), head("Toques"), head("Duração"), head("Situação")})}
				for _, i := range d.Inputs {
					ms, problem, c := "—", inputProblems(i), cWarn
					if i.MaxMs > 0 {
						ms = fmt.Sprintf("%d–%d ms", i.MinMs, i.MaxMs)
					}
					if problem == "" {
						problem, c = "ok", cText
					}
					rows = append(rows, cells([4]W{u.label(strings.TrimSpace(i.Input+" "+i.Label), txt{size: 13}),
						u.para(fmt.Sprint(i.Presses)), u.para(ms), u.label(problem, txt{size: 13, c: c})}))
				}
				kids = append(kids, func(gtx C) D { return col(gtx, 0, rows...) })
			}
			if len(d.Missing) > 0 {
				kids = append(kids, u.para("Sem registro: "+strings.Join(d.Missing, ", ")+" — não apertados, inexistentes neste controle ou com defeito."))
			}
		}
		return append(kids, u.label(sum.LogPath, txt{size: 12, mono: true, c: cMuted, anywhere: true}))
	}, u.button(btn{key: "sum/open", text: "Abrir pasta", on: u.openLogs}),
		u.button(btn{key: "sum/close", text: "Fechar", primary: true, on: u.closeDialog}))
}
