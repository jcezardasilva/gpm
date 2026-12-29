package main

import (
	"fmt"
	"image"
	"image/color"
	"maps"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"gpm/internal/core"
	"gpm/internal/devices"
)

var logical = []option{
	{"south", "Face inferior"}, {"east", "Face direita"}, {"west", "Face esquerda"}, {"north", "Face superior"},
	{"l1", "Ombro esquerdo"}, {"r1", "Ombro direito"}, {"l2", "Gatilho esquerdo"}, {"r2", "Gatilho direito"},
	{"select", "Select / View"}, {"start", "Start / Menu"}, {"l3", "Analógico esq. (clique)"}, {"r3", "Analógico dir. (clique)"},
	{"home", "Home / Guia"}, {"dpad_up", "Direcional ↑"}, {"dpad_down", "Direcional ↓"},
	{"dpad_left", "Direcional ←"}, {"dpad_right", "Direcional →"},
}

var hatText = map[int]string{-1: "centro", 0: "↑", 45: "↗", 90: "→", 135: "↘", 180: "↓", 225: "↙", 270: "←", 315: "↖"}

var swatches = []string{"#ff5a5a", "#ff9f43", "#ffd93b", "#3ecf5a", "#2ed3c6", "#4f9dff", "#a06bff", "#ff6bcb"}

// capture takes the first physical input pressed after clicking "Mapear".
func (u *UI) capture(pressed []string) {
	fresh := ""
	for _, b := range pressed {
		if !slices.Contains(u.held, b) {
			fresh = b
			break
		}
	}
	u.held = pressed
	if fresh == "" {
		return
	}
	maps.DeleteFunc(u.draft.ButtonMap, func(k, v string) bool { return v == u.mapping || k == fresh })
	u.draft.ButtonMap[fresh] = u.mapping
	u.mapping, u.dirty = "", true
}

func (u *UI) save() {
	p := u.draft
	p.ButtonMap = maps.Clone(p.ButtonMap)
	if err := u.b.saveProfile(p); err != nil {
		u.fail("Erro ao salvar", err)
		return
	}
	u.dirty = false
	u.reload()
	u.toast("Perfil salvo", profileName(p), false)
}

func (u *UI) panel(gtx C, margin layout.Inset) {
	d := *u.current()
	left := []W{
		func(gtx C) D { return u.testerCard(gtx, d) },
		func(gtx C) D { return u.powerCard(gtx, d) },
		func(gtx C) D { return u.profileCard(gtx, d) },
	}
	mapping := func(gtx C) D { return u.mappingCard(gtx, d) }
	items := []W{
		func(gtx C) D {
			return layout.W.Layout(gtx, u.button(btn{key: "panel/back", text: "← Todos os controles", small: true, ghost: true, plain: true,
				on: func() { u.closePanel(nil) }}))
		},
		func(gtx C) D { return u.panelHeader(gtx, d) },
	}
	if float32(u.size.X)/gtx.Metric.PxPerDp <= 900 {
		items = append(items, func(gtx C) D { return col(gtx, 16, append(left[:1:1], append([]W{mapping}, left[1:]...)...)...) })
	} else {
		items = append(items, func(gtx C) D {
			g := gtx.Dp(16)
			total := gtx.Constraints.Max.X
			right := max(gtx.Dp(360), (total-g)/2)
			lg, rg := gtx, gtx
			lg.Constraints = layout.Constraints{Min: image.Pt(total-g-right, 0), Max: image.Pt(total-g-right, 1e6)}
			rg.Constraints = layout.Constraints{Min: image.Pt(right, 0), Max: image.Pt(right, 1e6)}
			ld := col(lg, 16, left...)
			st := op.Offset(image.Pt(total-right, 0)).Push(gtx.Ops)
			rd := mapping(rg)
			st.Pop()
			return D{Size: image.Pt(total, max(ld.Size.Y, rd.Size.Y))}
		})
	}
	u.scroll("panel", margin, 16, items...)(gtx)
}

func (u *UI) panelHeader(gtx C, d core.DeviceView) D {
	chip := func(s string, mono bool) W {
		return func(gtx C) D {
			return box{bg: cCard, line: cLine, radius: 99, inset: pads(2, 8)}.layout(gtx, u.label(s, txt{size: 12, c: cMuted, mono: mono}))
		}
	}
	api := "HID"
	if d.API == devices.APIXInput {
		api = "XInput"
	}
	meta := []W{func(gtx C) D {
		return box{bg: colorOf(u.draft), radius: 99, inset: pads(2, 10)}.layout(gtx,
			u.label(platformOf(u.draft.Platform).Name, txt{size: 12, bold: true, c: cDark}))
	}, chip(busLabel[string(d.Bus)], false), chip(api, false), chip(d.VID+":"+d.PID, true)}
	if !d.KnownProfile {
		meta = append(meta, func(gtx C) D {
			return box{bg: cCard, line: cAccent, radius: 99, inset: pads(2, 8)}.layout(gtx, u.label("novo", txt{size: 12, c: cAccent}))
		})
	}
	steamTip := "Sincronizar com a Steam: grava este mapa de botões na configuração de controles genéricos da Steam"
	steamOff := d.API == devices.APIXInput || u.dirty
	name := u.draft.Alias
	if name == "" {
		name = d.Name
	}
	buttons := []W{
		u.button(btn{key: "panel/forget", text: "Esquecer", icon: fromIcon(icTrash), ghost: true, danger: true,
			tip: "Esquecer este controle (apaga o perfil salvo)", on: func() {
				u.confirm(fmt.Sprintf("Esquecer o perfil de \"%s\"?", displayName(d)), "Esquecer", func() {
					u.dirty, u.selected = false, ""
					u.try("Não foi possível esquecer", u.b.forget(d.Key))
				})
			}}),
		u.button(btn{key: "panel/share", text: "Compartilhar", icon: fromIcon(icShare), ghost: true,
			tip: "Compartilhar este perfil por arquivo, link ou QR code", on: u.openShare}),
		u.button(btn{key: "panel/steam", text: "Sync", off: steamOff, tip: steamTip, on: u.openSteam}.withSteam()),
		u.button(btn{key: "panel/save", text: "Salvar", icon: fromIcon(icSave), primary: true, off: !u.dirty, tip: "Salvar perfil", on: u.save}),
	}
	title := func(gtx C) D {
		return col(gtx, 8, u.label(name, txt{size: 22, bold: true}), func(gtx C) D { return wrap(gtx, 6, 6, meta...) })
	}
	actions := func(gtx C) D { return wrap(gtx, 8, 8, buttons...) }
	if gtx.Constraints.Max.X < gtx.Dp(720) {
		return col(gtx, 12, title, actions)
	}
	return rowAlign(gtx, 16, layout.Start, flex{title}, actions)
}

func (b btn) withSteam() btn {
	b.icon = func(c color.NRGBA) W { return steamIcon(c, cCard) }
	return b
}

func (u *UI) testerCard(gtx C, d core.DeviceView) D {
	st := u.state(d.ID)
	ps := readPad(st, u.draft, u.draft.ButtonMap)
	opts := []option{{"", "Layout: automático"}}
	for _, id := range layoutOrder {
		opts = append(opts, option{id, "Layout: " + layouts[id].name})
	}
	pressed := strings.Join(st.Buttons, " ")
	if pressed == "" {
		pressed = "—"
	}
	hat, ok := hatText[st.Hat]
	if !ok {
		hat = fmt.Sprintf("%d°", st.Hat)
	}
	fact := func(name, value string) W {
		return func(gtx C) D {
			return row(gtx, 5, u.label(name, txt{size: 13, c: cMuted}), u.label(value, txt{size: 12, mono: true}))
		}
	}
	kids := []W{
		func(gtx C) D {
			return row(gtx, 8, flex{func(gtx C) D { gtx.Constraints.Min.X = gtx.Constraints.Max.X; return u.h3("Ao vivo")(gtx) }},
				u.dropdown("panel/layout", opts, u.draft.Layout, false, "Layout do controle", func(v string) {
					u.draft.Layout, u.dirty = v, true
				}))
		},
		func(gtx C) D {
			gtx.Constraints.Max.Y = min(gtx.Dp(280), gtx.Constraints.Max.X*padH/padW)
			return u.pad(gtx, func(c canvas) { drawPad(c, u.draft, ps, u.settings.ColorDrawings, u.mapping) })
		},
		func(gtx C) D { return wrap(gtx, 18, 4, fact("Pressionados:", pressed), fact("Direcional:", hat)) },
	}
	if len(st.Axes) > 0 {
		kids = append(kids, func(gtx C) D { return u.axes(gtx, st.Axes) })
	}
	if e := u.status[d.ID].Error; e != "" {
		kids = append(kids, u.label(e, txt{size: 13, c: cErr}))
	}
	return u.card(gtx, kids...)
}

func (u *UI) axes(gtx C, axes map[string]float64) D {
	names := slices.Sorted(maps.Keys(axes))
	gx, gy := gtx.Dp(14), gtx.Dp(6)
	width := gtx.Constraints.Max.X
	cols := max(1, (width+gx)/(gtx.Dp(150)+gx))
	w, h := (width-gx*(cols-1))/cols, gtx.Dp(18)
	for i, name := range names {
		v := float32(axes[name])
		st := op.Offset(image.Pt(i%cols*(w+gx), i/cols*(h+gy))).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, h))
		row(g, 8, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Dp(28)
			return u.text(gtx, name, txt{size: 12, mono: true, max: 1})
		}, flex{func(gtx C) D {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(6))
			bw, bh := float32(size.X), float32(size.Y)
			fillPath(gtx.Ops, rrect(0, 0, bw, bh, bh/2), cBg)
			defer clip.UniformRRect(image.Rectangle{Max: size}, size.Y/2).Push(gtx.Ops).Pop()
			fillPath(gtx.Ops, rrect(bw/2+min(0, v)*bw/2, 0, max(v, -v)*bw/2, bh, 0), cAccent)
			return D{Size: size}
		}}, func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Dp(42)
			return layout.E.Layout(gtx, u.label(fmt.Sprintf("%.2f", v), txt{size: 12, mono: true, c: cMuted, max: 1}))
		})
		st.Pop()
	}
	rows := (len(names) + cols - 1) / cols
	return D{Size: image.Pt(width, rows*(h+gy)-gy)}
}

func (u *UI) powerCard(gtx C, d core.DeviceView) D {
	p, ok := u.power[d.ID]
	battery, idle, off := "—", "—", "—"
	if ok {
		if battery = batteryText(p.Battery); battery == "" {
			battery = "não informada"
		}
		if p.IdleSeconds != nil {
			idle = idleText(p)
		}
		switch {
		case p.Battery.Wired:
			off = "não, enquanto estiver no cabo"
		case p.AutoOffMinutes != nil:
			off = fmt.Sprintf("após cerca de %d min sem uso (valor usual do modelo)", *p.AutoOffMinutes)
		default:
			off = "o controle não informa"
		}
	}
	kids := []W{u.h3("Bateria e vibração"), u.facts([][2]string{{"Bateria", battery}, {"Sem uso", idle}, {"Desliga sozinho", off}})}
	if p.CanVibrate {
		test := func(key, text, tip string, strong, weak float64) W {
			return u.button(btn{key: key, text: text, tip: tip, small: true, on: func() {
				id, power := d.ID, u.vib
				u.run(func() func() {
					err := u.b.vibrate(id, strong*power, weak*power)
					return func() { u.try("Não foi possível vibrar", err) }
				})
			}})
		}
		kids = append(kids,
			u.field(fmt.Sprintf("Intensidade da vibração  %.0f%%", u.vib*100), u.slider("panel/vib", u.vib, .1, 1, .1, func(v float64) { u.vib = v })),
			func(gtx C) D {
				return wrap(gtx, 8, 8, test("vib/both", "Testar os dois", "", 1, 1),
					test("vib/left", "Só o esquerdo", "Motor forte, de vibração grave", 1, 0),
					test("vib/right", "Só o direito", "Motor fraco, de vibração aguda", 0, 1),
					u.button(btn{key: "vib/stop", text: "Parar", small: true, ghost: true, on: func() { u.b.vibrator.Stop(d.ID) }}))
			})
		if d.API == devices.APIHID && d.Bus == devices.BusBluetooth {
			kids = append(kids, u.hint("Por Bluetooth, o teste muda o modo do controle. Se um jogo antigo parar de lê-lo, desligue e ligue o controle."))
		}
	} else if ok {
		kids = append(kids, u.hint("O GPM ainda não sabe fazer este modelo vibrar."))
	}
	return u.card(gtx, kids...)
}

// facts is a list of names and values in two columns.
func (u *UI) facts(list [][2]string) W {
	return func(gtx C) D {
		w := 0
		for _, f := range list {
			g := gtx
			g.Constraints.Min = image.Point{}
			m := op.Record(gtx.Ops)
			w = max(w, u.text(g, f[0], txt{size: 13, max: 1}).Size.X)
			m.Stop()
		}
		rows := make([]W, len(list))
		for i, f := range list {
			rows[i] = func(gtx C) D {
				return rowAlign(gtx, 14, layout.Start, func(gtx C) D {
					gtx.Constraints.Min.X = w
					return u.text(gtx, f[0], txt{size: 13, c: cMuted})
				}, flex{u.label(f[1], txt{size: 13, anywhere: strings.IndexByte(f[1], ' ') < 0})})
			}
		}
		return col(gtx, 4, rows...)
	}
}

func (u *UI) profileCard(gtx C, d core.DeviceView) D {
	p := &u.draft
	var plats []option
	for _, x := range devices.Platforms {
		plats = append(plats, option{string(x.ID), x.Name})
	}
	setColor := func(c string) { p.Color, u.dirty = c, true }
	key := "Chave do perfil: " + d.Key
	if d.Serial == "" {
		key += " (sem serial: compartilhado por todos deste modelo)"
	}
	return u.card(gtx, u.h3("Perfil"),
		u.field("Apelido", u.input(&u.alias, "Ex.: Controle do sofá", false, 0, func(s string) {
			if s = strings.TrimSpace(s); s != p.Alias {
				p.Alias, u.dirty = s, true
			}
		})),
		u.field("Plataforma", func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.dropdown("panel/platform", plats, p.Platform, false, "", func(v string) { p.Platform, u.dirty = v, true })(gtx)
		}),
		u.field("Cor", func(gtx C) D {
			auto := *p
			auto.Color = ""
			items := []W{u.swatch("", colorHex(auto), "Automática (cor da plataforma)", p.Color == "", setColor)}
			for _, c := range swatches {
				items = append(items, u.swatch(c, c, c, p.Color == c, setColor))
			}
			items = append(items, func(gtx C) D {
				ck := u.click(gtx, "panel/color", func() {
					from := colorOf(*p)
					u.run(func() func() {
						c, ok := pickColor(u.owner, from)
						if !ok {
							return nil
						}
						return func() { setColor(c) }
					})
				})
				u.tip(ck, "Outra cor")
				return ck.Layout(gtx, func(gtx C) D {
					size := image.Pt(gtx.Dp(40), gtx.Dp(26))
					line := cLine
					if p.Color != "" && !slices.Contains(swatches, p.Color) {
						line = cText
					}
					box{bg: cBg, line: line, radius: 6}.paint(gtx, size)
					e := float32(gtx.Dp(4))
					fillPath(gtx.Ops, rrect(e, e, float32(size.X)-2*e, float32(size.Y)-2*e, e/2), colorOf(*p))
					return D{Size: size}
				})
			})
			return wrap(gtx, 8, 8, items...)
		}),
		u.field(fmt.Sprintf("Zona morta  %.0f%%", p.Deadzone*100), u.slider("panel/deadzone", p.Deadzone, 0, .3, .01, func(v float64) {
			p.Deadzone, u.dirty = v, true
		})),
		u.toggle("panel/inverty", "Inverter eixo Y", p.InvertY, false, func(on bool) { p.InvertY, u.dirty = on, true }),
		u.label(key, txt{size: 12, mono: true, c: cMuted, anywhere: true}))
}

func (u *UI) swatch(value, shown, tip string, chosen bool, on func(string)) W {
	return func(gtx C) D {
		ck := u.click(gtx, "swatch/"+value, func() { on(value) })
		u.tip(ck, tip)
		return ck.Layout(gtx, func(gtx C) D {
			px := gtx.Dp(28)
			r := float32(px) / 2
			dp := gtx.Metric.PxPerDp
			fillPath(gtx.Ops, circle(r, r, r-3*dp), hex(shown))
			if chosen {
				strokePath(gtx.Ops, circle(r, r, r-dp/2), 1.5*dp, cText)
			}
			gtx.Constraints = layout.Exact(image.Pt(px, px))
			if value == "" {
				layout.Center.Layout(gtx, u.label("A", txt{size: 12, bold: true, c: cDark}))
			}
			return D{Size: image.Pt(px, px)}
		})
	}
}

func (u *UI) mappingCard(gtx C, d core.DeviceView) D {
	faces := platformOf(u.draft.Platform).Faces
	reverse := map[string]string{}
	for phys, l := range u.draft.ButtonMap {
		reverse[l] = phys
	}
	drawn := layoutOf(u.draft).drawn()
	on := readPad(u.state(d.ID), u.draft, u.draft.ButtonMap).on

	line := func(a, b, c W) W {
		return func(gtx C) D {
			return pads(5, 8).Layout(gtx, func(gtx C) D {
				return row(gtx, 8, flex{func(gtx C) D { gtx.Constraints.Min.X = gtx.Constraints.Max.X; return a(gtx) }},
					func(gtx C) D {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(62), gtx.Dp(62)
						return b(gtx)
					}, func(gtx C) D {
						gtx.Constraints.Min.X = gtx.Dp(106)
						return layout.E.Layout(gtx, c)
					})
			})
		}
	}
	head := func(s string) W { return u.label(s, txt{size: 11, bold: true, upper: true, c: cMuted}) }
	rows := []W{line(head("Botão"), head("Entrada"), gap)}
	for _, l := range logical {
		phys := reverse[l.id]
		pill := cKey
		if on[l.id] {
			pill = cAccent
		}
		face := faces[l.id]
		if face == "" {
			face = l.id
		}
		text, active := "Mapear", u.mapping == l.id
		if active {
			text = "Aperte…"
		}
		shown := phys
		if shown == "" {
			shown = "—"
		}
		r := line(func(gtx C) D {
			return row(gtx, 6, func(gtx C) D {
				return box{bg: pill, radius: 6, inset: pads(1, 8)}.layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.X = gtx.Dp(12)
					return layout.Center.Layout(gtx, u.label(face, txt{bold: true, max: 1}))
				})
			}, flex{u.label(l.name, txt{})})
		}, u.label(shown, txt{size: 12, mono: true, max: 1}), func(gtx C) D {
			return row(gtx, 4, u.button(btn{key: "map/" + l.id, text: text, small: true, active: active, on: func() {
				if u.mapping == l.id {
					u.mapping = ""
					return
				}
				u.mapping, u.held = l.id, u.state(u.selected).Buttons
			}}), u.button(btn{key: "unmap/" + l.id, text: "✕", tip: "Limpar", small: true, ghost: true, off: phys == "", on: func() {
				delete(u.draft.ButtonMap, phys)
				u.dirty = true
			}}))
		})
		rows = append(rows, func(gtx C) D {
			paint.FillShape(gtx.Ops, cLine, clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))}.Op())
			if !drawn[l.id] {
				defer fade(gtx, .45).Pop()
			}
			return r(gtx)
		})
	}
	return u.card(gtx, func(gtx C) D {
		return row(gtx, 8, flex{func(gtx C) D { gtx.Constraints.Min.X = gtx.Constraints.Max.X; return u.h3("Mapa de botões")(gtx) }},
			u.button(btn{key: "map/reset", text: "Restaurar padrão", small: true, ghost: true, on: func() {
				u.draft.ButtonMap, u.dirty = defaultMap(d), true
			}}))
	}, u.rich("Clique em *Mapear* e aperte o botão físico correspondente.", txt{size: 12, c: cMuted}),
		func(gtx C) D { return col(gtx, 0, rows...) })
}
