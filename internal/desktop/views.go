package desktop

import (
	"fmt"
	"image"
	"image/color"
	"path"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"one2drive/internal/engine"
)

// --- Root shell: Persistent Sidebar + Main Content Canvas ---

func (u *windowUI) draw(gtx layout.Context) layout.Dimensions {
	view := u.snapshot()
	if view.themeName != "" && view.themeName != u.appliedTheme {
		u.appliedTheme = view.themeName
		u.syncMaterialTheme(view.themeName)
		if u.hwnd != 0 {
			hwnd := u.hwnd
			dark := u.pal.dark
			go applyNativeTitleBar(hwnd, dark)
		}
	}
	fillRect(gtx, gtx.Constraints.Max, u.pal.canvasBG)

	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.sidebar(gtx, view)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.vDivider(gtx, u.pal.sidebarBorder)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.List(u.theme, &u.mainList).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(28), Bottom: unit.Dp(32), Left: unit.Dp(32), Right: unit.Dp(32)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return centeredMaxWidth(gtx, unit.Dp(1040), func(gtx layout.Context) layout.Dimensions {
						children := make([]layout.FlexChild, 0, 5)
						if u.hasMissingRequiredDeps(view) {
							children = append(children,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.missingDepsBanner(gtx, view)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
							)
						}
						if view.message != "" {
							children = append(children,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									isBusyMsg := (view.busy || view.previewRunning || view.connecting) && !view.messageIsError
									if isBusyMsg {
										var elapsed time.Duration
										if !view.busyStartedAt.IsZero() {
											elapsed = time.Since(view.busyStartedAt)
										} else if view.previewProgress.Active && !view.previewProgress.StartedAt.IsZero() {
											elapsed = time.Since(view.previewProgress.StartedAt)
										}
										var cancelClk *widget.Clickable
										var cancelLabel string
										var onCancel func()
										if view.previewRunning || view.previewProgress.Active {
											cancelClk = &u.bannerCancelBtn
											cancelLabel = "Cancelar"
											onCancel = u.doCancelPreview
										} else if view.connecting {
											cancelClk = &u.cancelConnect
											cancelLabel = "Cancelar"
											onCancel = u.doCancelConnect
										}
										return u.busyBanner(gtx, view.message, elapsed, cancelClk, cancelLabel, onCancel)
									}
									bg, fg := u.pal.primarySoft, u.pal.primary
									if view.messageIsError {
										bg, fg = u.pal.dangerSoft, u.pal.danger
									}
									return u.banner(gtx, bg, fg, view.message, &u.dismissMsgBtn, func() {
										u.setState(func(s *uiState) { s.message = ""; s.messageIsError = false })
									})
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
							)
						}
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							switch view.page {
							case 0:
								return u.overviewPage(gtx, view)
							case 1:
								return u.migratePage(gtx, view)
							case 2:
								return u.accountsPage(gtx, view)
							case 3:
								return u.historyPage(gtx, view)
							default:
								return u.settingsPage(gtx, view)
							}
						}))
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
					})
				})
			})
		}),
	)
}

func (u *windowUI) sidebar(gtx layout.Context, view uiState) layout.Dimensions {
	wPx := gtx.Dp(248)
	gtx.Constraints.Min.X = wPx
	gtx.Constraints.Max.X = wPx
	fillRect(gtx, image.Pt(wPx, gtx.Constraints.Max.Y), u.pal.sidebarBG)

	isRunning := view.job.State == "running"
	isPausedLive := view.job.State == "paused" && view.job.CanResume
	migrateBadge := ""
	migrateColor := u.pal.primary
	if isRunning {
		migrateBadge = "Ativa"
		migrateColor = u.pal.primary
	} else if isPausedLive {
		migrateBadge = "Pausa"
		migrateColor = u.pal.warn
	}

	accBadge := ""
	if len(view.accounts) > 0 {
		accBadge = fmt.Sprintf("%d", len(view.accounts))
	}
	histBadge := ""
	if len(view.history) > 0 {
		histBadge = fmt.Sprintf("%d", len(view.history))
	}

	return layout.Inset{Top: unit.Dp(22), Bottom: unit.Dp(18), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// Brand header
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6), Bottom: unit.Dp(22)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.brandMarkWidget(unit.Dp(38))),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									lbl := material.H6(u.theme, "One2Drive")
									lbl.Font.Weight = font.Bold
									lbl.TextSize = unit.Sp(17)
									lbl.Color = u.pal.text
									return lbl.Layout(gtx)
								}),
								layout.Rigid(u.captionText("v1.0.0 · Cloud Studio", u.pal.textMuted)),
							)
						}),
					)
				})
			}),
			// Nav items with vector icons
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.navItem(gtx, &u.navOverview, icoDashboard, "Visão Geral", "", u.pal.primary, view.page == 0, func() { u.setPage(0) })
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.navItem(gtx, &u.navMigrate, icoTransfer, "Migrar", migrateBadge, migrateColor, view.page == 1, func() { u.setPage(1) })
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.navItem(gtx, &u.navAccounts, icoCloud, "Contas", accBadge, u.pal.textMuted, view.page == 2, func() { u.setPage(2) })
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.navItem(gtx, &u.navHistory, icoHistory, "Histórico", histBadge, u.pal.textMuted, view.page == 3, func() { u.setPage(3) })
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.navItem(gtx, &u.navSettings, icoSettings, "Configurações", "", u.pal.primary, view.page == 4, func() { u.setPage(4) })
			}),
			// Flexible spacer
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
			// Mini live transfer or preview scan card
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if isRunning || isPausedLive {
					return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.sidebarLiveCard(gtx, view.job, isPausedLive)
					})
				}
				if view.previewRunning || view.previewProgress.Active {
					return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.sidebarPreviewCard(gtx, view)
					})
				}
				return layout.Dimensions{}
			}),
			// Footer divider
			layout.Rigid(u.hDivider),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			// Engine status pill / install CTA
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if view.engineStatus.Available {
					ver := "Motor pronto"
					if view.engineStatus.Version != "" {
						ver = view.engineStatus.Version
					}
					return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.pillWithIcon(gtx, u.pal.successSoft, u.pal.success, icoZap, ver)
					})
				}
				return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.primaryBtnIcon(gtx, &u.installEngine, icoDownload, "Instalar motor", !view.busy, u.doInstallEngine)
				})
			}),
			// Theme switcher
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				icon := icoSun
				label := "Tema claro"
				if !u.pal.dark {
					icon = icoMoon
					label = "Tema escuro"
				}
				return u.secondaryBtnIcon(gtx, &u.toggleThemeBtn, icon, label, true, u.doToggleTheme)
			}),
		)
	})
}

func (u *windowUI) sidebarLiveCard(gtx layout.Context, job engine.JobProgress, pausedLive bool) layout.Dimensions {
	frac := jobFraction(job)
	accent := u.pal.primary
	icon := icoZap
	title := "Em streaming"
	if pausedLive {
		accent = u.pal.warn
		icon = icoPause
		title = "Pausada (RAM)"
	}
	clicked := u.sidebarLiveBtn.Clicked(gtx)
	dims := roundedPanel(gtx, u.pal.surfaceAlt, fgWithAlpha(accent, 0x60), unit.Dp(10), 1, func(gtx layout.Context) layout.Dimensions {
		return material.Clickable(gtx, &u.sidebarLiveBtn, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				statusText := fmt.Sprintf("%s/s · ver detalhes", formatBytes(int64(job.Speed)))
				if !pausedLive && frac <= 0.001 {
					statusText = fmt.Sprintf("Verificando (%s)", formatCount(job.Checks))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !pausedLive {
									return pulsingDot(gtx, unit.Dp(10), accent)
								}
								return drawIcon(gtx, icon, unit.Dp(13), accent)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
							layout.Flexed(1, u.labelText(title, accent, unit.Sp(12), font.SemiBold)),
							layout.Rigid(u.labelText(fmt.Sprintf("%.0f%%", frac*100), u.pal.text, unit.Sp(12), font.Bold)),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return animatedProgressBar(gtx, frac, unit.Dp(6), u.pal.track, accent, !pausedLive)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(5)}.Layout),
					layout.Rigid(u.captionText(statusText, u.pal.textMuted)),
				)
			})
		})
	})
	if clicked {
		u.setPage(1)
	}
	return dims
}

func (u *windowUI) sidebarPreviewCard(gtx layout.Context, view uiState) layout.Dimensions {
	clicked := u.sidebarLiveBtn.Clicked(gtx)
	p := view.previewProgress
	dims := roundedPanel(gtx, u.pal.surfaceAlt, fgWithAlpha(u.pal.primary, 0x60), unit.Dp(10), 1, func(gtx layout.Context) layout.Dimensions {
		return material.Clickable(gtx, &u.sidebarLiveBtn, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				detail := "Comparando arquivos..."
				if p.Checked > 0 {
					detail = fmt.Sprintf("%s verificados · ver", formatCount(p.Checked))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return pulsingDot(gtx, unit.Dp(10), u.pal.primary)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
							layout.Flexed(1, u.labelText("Analisando prévia", u.pal.primary, unit.Sp(12), font.SemiBold)),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return indeterminateProgressBar(gtx, unit.Dp(5), u.pal.track, u.pal.primary)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(5)}.Layout),
					layout.Rigid(u.captionText(detail, u.pal.textMuted)),
				)
			})
		})
	})
	if clicked {
		u.setPage(1)
	}
	return dims
}

// --- Page 0: Visão Geral (Dashboard) ---

func (u *windowUI) overviewPage(gtx layout.Context, view uiState) layout.Dimensions {
	var totalBytes int64
	var totalFiles int
	for _, h := range view.history {
		totalBytes += h.BytesCopied
		totalFiles += h.CopiedFiles
	}

	engineVal := "Ausente"
	engineSub := "Clique para instalar"
	engineCol := u.pal.warn
	engineSoft := u.pal.warnSoft
	if view.engineStatus.Available {
		engineVal = "Pronto · RAM"
		engineSub = view.engineStatus.Version
		engineCol = u.pal.success
		engineSoft = u.pal.successSoft
	}

	isActive := view.job.State == "running" || (view.job.State == "paused" && view.job.CanResume)

	children := []layout.FlexChild{
		// Header row
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.pageTitle("Visão Geral", "Central de migração bidirecional em streaming entre OneDrive e Google Drive.")),
				layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(view.accounts) < 2 {
						return u.primaryBtnIcon(gtx, &u.ctaConnectBtn, icoPlus, "Conectar contas", true, func() { u.setPage(2) })
					}
					return u.primaryBtnIcon(gtx, &u.ctaMigrateBtn, icoTransfer, "Nova migração", true, func() { u.setPage(1) })
				}),
			)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
		// 4 KPI Cards with iconTile
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.kpiCard(gtx, icoDatabase, "TOTAL MIGRADO", formatBytes(totalBytes), "em todas as execuções", u.pal.primary, u.pal.primarySoft)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.kpiCard(gtx, icoFiles, "ARQUIVOS COPIADOS", formatCount(totalFiles), fmt.Sprintf("%d execuções registradas", len(view.history)), u.pal.accent, fgWithAlpha(u.pal.accent, 0x26))
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.kpiCard(gtx, icoCloud, "CONTAS PRONTAS", fmt.Sprintf("%d", len(view.accounts)), "Google Drive · OneDrive", u.pal.oneDrive, u.pal.oneDriveSoft)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.kpiCard(gtx, icoZap, "MOTOR STREAMING", engineVal, engineSub, engineCol, engineSoft)
				}),
			)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
	}

	if isActive {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.progressCard(gtx, view.job)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		)
	} else if len(view.accounts) < 2 {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.onboardingHeroCard(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		)
	} else {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.quickMigrateHeroCard(gtx, view)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		)
	}

	// Trust strip
	children = append(children,
		layout.Rigid(u.trustStrip),
		layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
		// Connected accounts summary
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
				items := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, u.sectionHeaderWithIcon(icoCloud, u.pal.oneDriveSoft, u.pal.oneDrive, "Contas conectadas", "")),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.textLink(gtx, &u.ctaManageAccounts, "Gerenciar contas", u.pal.primary, func() { u.setPage(2) })
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				}
				if len(view.accounts) == 0 {
					items = append(items, layout.Rigid(u.mutedText("Nenhuma conta conectada ainda. Vá em Contas para conectar OneDrive e Google Drive.")))
				} else {
					for i, a := range view.accounts {
						acc := a
						if i > 0 {
							items = append(items, layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout))
						}
						items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.compactAccountRow(gtx, acc)
						}))
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
			})
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
		// Recent history (last 3)
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
				items := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, u.sectionHeaderWithIcon(icoHistory, u.pal.primarySoft, u.pal.primary, "Atividade recente", "")),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.textLink(gtx, &u.ctaViewHistory, "Ver histórico completo", u.pal.primary, func() { u.setPage(3) })
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				}
				if len(view.history) == 0 {
					items = append(items, layout.Rigid(u.mutedText("Nenhuma migração realizada ainda.")))
				} else {
					limit := len(view.history)
					if limit > 3 {
						limit = 3
					}
					for i := 0; i < limit; i++ {
						rec := view.history[i]
						if i > 0 {
							items = append(items, layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout))
						}
						items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.historyRow(gtx, view, rec, "ov:")
						}))
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
			})
		}),
	)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *windowUI) onboardingHeroCard(gtx layout.Context) layout.Dimensions {
	stepItem := func(kind iconKind, num, title, desc string, accent, soft color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return iconTile(gtx, kind, unit.Dp(32), unit.Dp(16), soft, accent)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.pill(gtx, soft, accent, num)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
					layout.Rigid(u.labelText(title, u.pal.text, unit.Sp(13.5), font.SemiBold)),
					layout.Rigid(layout.Spacer{Height: unit.Dp(3)}.Layout),
					layout.Rigid(u.captionText(desc, u.pal.textMuted)),
				)
			})
		}
	}

	return roundedPanel(gtx, u.pal.surface, fgWithAlpha(u.pal.primary, 0x65), unit.Dp(12), 1.5, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.sectionHeaderWithIcon(icoZap, u.pal.primarySoft, u.pal.primary, "Comece em 3 passos simples", "Configure uma única vez e migre sem usar espaço em disco.")),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.primaryBtnIcon(gtx, &u.heroStudioBtn, icoPlus, "Conectar contas", true, func() { u.setPage(2) })
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Flexed(1, stepItem(icoCloud, "Passo 1", "Conecte as nuvens", "OneDrive em 1 clique e Google Drive (JSON ou Drive Virtual).", u.pal.oneDrive, u.pal.oneDriveSoft)),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Flexed(1, stepItem(icoFolder, "Passo 2", "Escolha as pastas", "Defina origem, destino e ative a subpasta automática.", u.pal.accent, fgWithAlpha(u.pal.accent, 0x26))),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Flexed(1, stepItem(icoPlay, "Passo 3", "Migre em RAM", "Streaming rápido com pausa real sem re-escanear tudo.", u.pal.success, u.pal.successSoft)),
					)
				}),
			)
		})
	})
}

func (u *windowUI) quickMigrateHeroCard(gtx layout.Context, view uiState) layout.Dimensions {
	srcAcc, hasSrc := findAccount(view.accounts, u.sourceAccount.Value)
	dstAcc, hasDst := findAccount(view.accounts, u.destAccount.Value)
	if !hasSrc || !hasDst {
		srcAcc = view.accounts[0]
		dstAcc = view.accounts[1]
	}
	destPreview := view.destPath
	if u.autoSubfolder.Value {
		destPreview = engine.ResolveDestinationPath(srcAcc, view.destPath, true)
	}
	destPill := pathOrRoot(destPreview)

	return roundedPanel(gtx, u.pal.surface, fgWithAlpha(u.pal.primary, 0x65), unit.Dp(12), 1.5, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return drawProviderLogo(gtx, srcAcc.Provider, unit.Dp(30))
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(u.captionText("ORIGEM", u.pal.textMuted)),
									layout.Rigid(u.labelText(providerLabel(srcAcc.Provider), u.pal.text, unit.Sp(13), font.SemiBold)),
								)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return drawIcon(gtx, icoArrowRight, unit.Dp(18), u.pal.primary)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return drawProviderLogo(gtx, dstAcc.Provider, unit.Dp(30))
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(u.captionText("DESTINO", u.pal.textMuted)),
									layout.Rigid(u.labelText(providerLabel(dstAcc.Provider), u.pal.text, unit.Sp(13), font.SemiBold)),
								)
							}),
						)
					})
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(u.labelText("Pronto para migração incremental", u.pal.text, unit.Sp(14.5), font.SemiBold)),
						layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.pillWithIcon(gtx, u.pal.primarySoft, u.pal.primary, icoFolder, destPill)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.softBtnIcon(gtx, &u.heroStudioBtn, icoTransfer, "Abrir estúdio", true, func() { u.setPage(1) })
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.primaryBtnIcon(gtx, &u.heroStartBtn, icoPlay, "Iniciar migração", !view.busy && view.engineStatus.Available, func() {
						u.setPage(1)
						u.doStartMigrate()
					})
				}),
			)
		})
	})
}

func (u *windowUI) compactAccountRow(gtx layout.Context, acc engine.Account) layout.Dimensions {
	bg, fg, pLabel := u.providerBadgeColors(acc.Provider)
	quotaText := "Espaço não informado"
	if acc.Quota.Known {
		quotaText = fmt.Sprintf("%s livres de %s", formatBytes(acc.Quota.Free), formatBytes(acc.Quota.Total))
	}
	return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drawProviderLogo(gtx, acc.Provider, unit.Dp(26))
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.labelText(cleanAccountLabel(acc), u.pal.text, unit.Sp(13.5), font.SemiBold)),
							layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.pill(gtx, bg, fg, pLabel)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout),
					layout.Rigid(u.captionText(quotaText, u.pal.textMuted)),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !acc.Quota.Known || acc.Quota.Total <= 0 {
					return layout.Dimensions{}
				}
				frac := float32(acc.Quota.Used) / float32(acc.Quota.Total)
				gtx.Constraints.Max.X = gtx.Dp(140)
				gtx.Constraints.Min.X = gtx.Dp(140)
				barCol := u.pal.primary
				if frac > 0.85 {
					barCol = u.pal.warn
				}
				return progressBar(gtx, frac, unit.Dp(7), u.pal.track, barCol)
			}),
		)
	})
}

// --- Page 1: Migrar (Transfer Studio) ---

func (u *windowUI) migratePage(gtx layout.Context, view uiState) layout.Dimensions {
	header := layout.Rigid(u.pageTitle("Migrar arquivos", "Streaming direto em memória entre nuvens. Os originais permanecem intactos."))

	if len(view.accounts) < 2 {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			header,
			layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(u.sectionHeaderWithIcon(icoCloud, u.pal.primarySoft, u.pal.primary, "Conecte pelo menos duas contas", "Para transferir arquivos entre OneDrive e Google Drive, conecte as duas contas primeiro.")),
						layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.primaryBtnIcon(gtx, &u.ctaConnectBtn, icoPlus, "Ir para Contas", true, func() { u.setPage(2) })
						}),
					)
				})
			}),
		)
	}

	isRunning := view.job.State == "running"
	isPausedLive := view.job.State == "paused" && view.job.CanResume
	hasActive := isRunning || isPausedLive
	previewActive := view.previewRunning || view.previewProgress.Active
	srcAcc, hasSrc := findAccount(view.accounts, u.sourceAccount.Value)
	dstAcc, hasDst := findAccount(view.accounts, u.destAccount.Value)
	if !hasSrc {
		srcAcc = view.accounts[0]
	}
	if !hasDst {
		dstAcc = view.accounts[1]
	}
	effectiveDestPath := view.destPath
	if u.autoSubfolder.Value {
		effectiveDestPath = engine.ResolveDestinationPath(srcAcc, view.destPath, true)
	}

	children := []layout.FlexChild{
		header,
		layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
		// Visual pipeline banner
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.pipelineBanner(gtx, srcAcc, dstAcc, view.sourcePath, effectiveDestPath, !hasActive)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
		// Side selector cards
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.sideSelectorCard(gtx, "Origem (leitura)", &u.sourceAccount, u.sourceCardClicks, view.accounts, view.sourcePath, "", &u.pickSource, &u.quickRootSrcBtn, "source", !hasActive)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.sideSelectorCard(gtx, "Destino (cópia)", &u.destAccount, u.destCardClicks, view.accounts, view.destPath, effectiveDestPath, &u.pickDest, &u.quickRootDstBtn, "dest", !hasActive)
				}),
			)
		}),
	}

	if view.browserOpen {
		children = append(children,
			layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.folderBrowser(gtx, view)
			}),
		)
	}

	children = append(children,
		layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		// Transfer settings card
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx,
									layout.Rigid(u.labelText("ESTRATÉGIA DE CÓPIA", u.pal.textMuted, unit.Sp(11.5), font.SemiBold)),
									layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.segmentedControl(gtx, []segOption{
											{
												label:  "Incremental inteligente",
												active: u.syncMode.Value != string(engine.ModeNewOnly),
												click:  &u.segModeSmart,
												action: func() {
													if !hasActive {
														u.syncMode.Value = string(engine.ModeSmart)
														u.setState(func(s *uiState) { s.hasPreview = false })
													}
												},
											},
											{
												label:  "Somente novos",
												active: u.syncMode.Value == string(engine.ModeNewOnly),
												click:  &u.segModeNewOnly,
												action: func() {
													if !hasActive {
														u.syncMode.Value = string(engine.ModeNewOnly)
														u.setState(func(s *uiState) { s.hasPreview = false })
													}
												},
											},
										})
									}),
								)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(20)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx,
									layout.Rigid(u.labelText("STREAMS EM RAM", u.pal.textMuted, unit.Sp(11.5), font.SemiBold)),
									layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.segmentedControl(gtx, []segOption{
											{label: "2", active: u.streamCount.Value == "2", click: &u.segStream2, action: func() {
												if !hasActive {
													u.streamCount.Value = "2"
												}
											}},
											{label: "4 (padrão)", active: u.streamCount.Value == "4", click: &u.segStream4, action: func() {
												if !hasActive {
													u.streamCount.Value = "4"
												}
											}},
											{label: "6", active: u.streamCount.Value == "6", click: &u.segStream6, action: func() {
												if !hasActive {
													u.streamCount.Value = "6"
												}
											}},
										})
									}),
								)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
					layout.Rigid(u.hDivider),
					layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								sw := material.Switch(u.theme, &u.autoSubfolder, "Subpasta automática")
								sw.Color.Enabled = u.pal.primary
								sw.Color.Disabled = u.pal.borderStrong
								return sw.Layout(gtx)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(u.labelText("Salvar em subpasta da origem (gdrive_migracao / onedrive_migracao)", u.pal.text, unit.Sp(13), font.Medium)),
									layout.Rigid(u.captionText("Na raiz, a pasta da migração inversa é ignorada automaticamente para evitar loop.", u.pal.textMuted)),
								)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
					// Action buttons with icons
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if isPausedLive {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.successBtnIcon(gtx, &u.resumeBtn, icoPlay, "Retomar migração", true, u.doResumeMigrate)
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.dangerBtnIcon(gtx, &u.stopBtn, icoStop, "Parar", true, u.doStopMigrate)
								}),
							)
						}
						if isRunning {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.warnBtnIcon(gtx, &u.pauseBtn, icoPause, "Pausar", true, u.doPauseMigrate)
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.dangerBtnIcon(gtx, &u.stopBtn, icoStop, "Parar", true, u.doStopMigrate)
								}),
							)
						}
						if previewActive {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.secondaryBtnIcon(gtx, &u.previewBtn, icoSearch, "Analisando...", false, nil)
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.dangerBtnIcon(gtx, &u.cancelPreviewBtn, icoClose, "Cancelar análise", true, u.doCancelPreview)
								}),
							)
						}
						canPreview := !view.busy
						canStart := !view.busy && !(view.hasPreview && view.preview.InsufficientSpace)
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.secondaryBtnIcon(gtx, &u.previewBtn, icoSearch, "Analisar prévia", canPreview, u.doPreview)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.primaryBtnIcon(gtx, &u.startBtn, icoPlay, "Iniciar migração", canStart, u.doStartMigrate)
							}),
						)
					}),
				)
			})
		}),
	)

	if previewActive {
		children = append(children,
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.previewScanningCard(gtx, view)
			}),
		)
	}

	if view.hasPreview {
		children = append(children,
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.previewCard(gtx, view.preview)
			}),
		)
	}

	if view.job.State != "" && view.job.State != "idle" {
		children = append(children,
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.progressCard(gtx, view.job)
			}),
		)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *windowUI) pipelineBanner(gtx layout.Context, src, dst engine.Account, srcPath, dstEffective string, enabled bool) layout.Dimensions {
	node := func(tag string, acc engine.Account, folder string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawProviderLogo(gtx, acc.Provider, unit.Dp(32))
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.labelText(tag, u.pal.textMuted, unit.Sp(10.5), font.SemiBold)),
						layout.Rigid(u.labelText(cleanAccountLabel(acc), u.pal.text, unit.Sp(13.5), font.SemiBold)),
						layout.Rigid(u.captionText(pathOrRoot(folder), u.pal.primary)),
					)
				}),
			)
		}
	}

	return roundedPanel(gtx, u.pal.surface, fgWithAlpha(u.pal.primary, 0x50), unit.Dp(12), 1, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(14), Bottom: unit.Dp(14), Left: unit.Dp(18), Right: unit.Dp(18)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, node("ORIGEM", src, srcPath)),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawIcon(gtx, icoArrowRight, unit.Dp(18), u.pal.textMuted)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.softBtnIcon(gtx, &u.swapDir, icoTransfer, "Inverter", enabled, u.doSwapDirection)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawIcon(gtx, icoArrowRight, unit.Dp(18), u.pal.textMuted)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, node("DESTINO FINAL", dst, dstEffective)),
			)
		})
	})
}

func (u *windowUI) sideSelectorCard(gtx layout.Context, title string, enum *widget.Enum, cardClicks map[string]*widget.Clickable, accounts []engine.Account, selectedPath, effectiveDestPath string, pickBtn, rootBtn *widget.Clickable, side string, enabled bool) layout.Dimensions {
	return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
		items := []layout.FlexChild{
			layout.Rigid(u.labelText(strings.ToUpper(title), u.pal.textMuted, unit.Sp(11.5), font.SemiBold)),
			layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
		}
		for i, a := range accounts {
			acc := a
			if i > 0 {
				items = append(items, layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout))
			}
			selected := enum.Value == acc.ID
			clk := u.clickable(cardClicks, acc.ID)
			items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				clicked := enabled && clk.Clicked(gtx)
				bg := u.pal.surfaceAlt
				border := u.pal.border
				sw := float32(1)
				if selected {
					bg = u.pal.primarySoft
					border = u.pal.primary
					sw = 1.5
				}
				d := roundedPanel(gtx, bg, border, unit.Dp(10), sw, func(gtx layout.Context) layout.Dimensions {
					content := func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							sub := "Espaço não informado"
							if acc.Quota.Known {
								sub = fmt.Sprintf("%s livres de %s", formatBytes(acc.Quota.Free), formatBytes(acc.Quota.Total))
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return drawProviderLogo(gtx, acc.Provider, unit.Dp(26))
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(u.labelText(cleanAccountLabel(acc), u.pal.text, unit.Sp(13), font.SemiBold)),
										layout.Rigid(u.captionText(sub, u.pal.textMuted)),
									)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !selected {
										return layout.Dimensions{}
									}
									return iconTile(gtx, icoCheck, unit.Dp(22), unit.Dp(13), u.pal.primary, u.pal.onPrimary)
								}),
							)
						})
					}
					if !enabled {
						return content(gtx)
					}
					return material.Clickable(gtx, clk, content)
				})
				if clicked {
					enum.Value = acc.ID
					u.setState(func(s *uiState) {
						if side == "dest" {
							s.destPath = ""
						} else {
							s.sourcePath = ""
						}
						s.hasPreview = false
						s.browserOpen = false
					})
				}
				return d
			}))
		}

		// Selected account quota bar
		if sel, ok := findAccount(accounts, enum.Value); ok && sel.Quota.Known && sel.Quota.Total > 0 {
			frac := float32(sel.Quota.Used) / float32(sel.Quota.Total)
			barCol := u.pal.primary
			if frac > 0.85 {
				barCol = u.pal.warn
			}
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return progressBar(gtx, frac, unit.Dp(6), u.pal.track, barCol)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
				layout.Rigid(u.captionText(fmt.Sprintf("%.0f%% usado · %s livres de %s", frac*100, formatBytes(sel.Quota.Free), formatBytes(sel.Quota.Total)), u.pal.textMuted)),
			)
		}

		displayPath := "Raiz (todos os arquivos)"
		if selectedPath != "" {
			displayPath = "/" + selectedPath
		}
		items = append(items,
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				row := []layout.FlexChild{
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return drawIcon(gtx, icoFolder, unit.Dp(15), u.pal.textMuted)
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
								layout.Flexed(1, u.captionText(displayPath, u.pal.textSec)),
							)
						})
					}),
				}
				if selectedPath != "" {
					row = append(row,
						layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.secondaryBtnIcon(gtx, rootBtn, icoClose, "Raiz", enabled, func() {
								u.setState(func(s *uiState) {
									if side == "dest" {
										s.destPath = ""
									} else {
										s.sourcePath = ""
									}
									s.hasPreview = false
								})
							})
						}),
					)
				}
				row = append(row,
					layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.secondaryBtnIcon(gtx, pickBtn, icoFolder, "Escolher", enabled, func() {
							u.openFolderBrowser(side)
						})
					}),
				)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
			}),
		)
		if side == "dest" && effectiveDestPath != "" && effectiveDestPath != selectedPath {
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.pillWithIcon(gtx, u.pal.primarySoft, u.pal.primary, icoFolder, "Destino final: /"+effectiveDestPath)
				}),
			)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
	})
}

func (u *windowUI) folderBrowser(gtx layout.Context, view uiState) layout.Dimensions {
	sideLabel := "origem"
	if view.browserFor == "dest" {
		sideLabel = "destino"
	}
	curr := "Raiz"
	if view.browserPath != "" {
		curr = "/" + view.browserPath
	}
	return roundedPanel(gtx, u.pal.surface, u.pal.primary, unit.Dp(12), 1.5, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return drawIcon(gtx, icoFolder, unit.Dp(17), u.pal.primary)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Flexed(1, u.labelText(fmt.Sprintf("Navegar pasta de %s: %s", sideLabel, curr), u.pal.text, unit.Sp(13.5), font.SemiBold)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.secondaryBtn(gtx, &u.browserRoot, "Raiz", !view.browserLoading, func() { u.loadBrowserPath("") })
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.secondaryBtn(gtx, &u.browserUp, "Voltar", !view.browserLoading && view.browserPath != "", func() {
								parent := path.Dir(view.browserPath)
								if parent == "." {
									parent = ""
								}
								u.loadBrowserPath(parent)
							})
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.primaryBtnIcon(gtx, &u.browserUse, icoCheck, "Usar esta pasta", true, u.applyBrowserPath)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.secondaryBtnIcon(gtx, &u.browserClose, icoClose, "Fechar", true, func() {
								u.setState(func(s *uiState) { s.browserOpen = false })
							})
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				layout.Rigid(u.hDivider),
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if view.browserLoading {
						return u.mutedText("Carregando subpastas...")(gtx)
					}
					if view.browserError != "" {
						return u.banner(gtx, u.pal.dangerSoft, u.pal.danger, view.browserError, nil, nil)
					}
					if len(view.browserFolders) == 0 {
						return u.mutedText("Nenhuma subpasta neste nível.")(gtx)
					}
					gtx.Constraints.Max.Y = gtx.Dp(200)
					return material.List(u.theme, &u.browserList).Layout(gtx, len(view.browserFolders), func(gtx layout.Context, i int) layout.Dimensions {
						f := view.browserFolders[i]
						btn := u.clickable(u.folderClicks, f.Path)
						clicked := btn.Clicked(gtx)
						d := layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return material.Clickable(gtx, btn, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Top: unit.Dp(5), Bottom: unit.Dp(5), Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return drawIcon(gtx, icoFolder, unit.Dp(15), u.pal.primary)
										}),
										layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
										layout.Rigid(u.labelText(f.Name, u.pal.textSec, unit.Sp(13), font.Medium)),
									)
								})
							})
						})
						if clicked {
							u.loadBrowserPath(f.Path)
						}
						return d
					})
				}),
			)
		})
	})
}

func (u *windowUI) previewScanningCard(gtx layout.Context, view uiState) layout.Dimensions {
	p := view.previewProgress
	var elapsedSec int64
	if !view.busyStartedAt.IsZero() {
		elapsedSec = int64(time.Since(view.busyStartedAt).Seconds())
	} else if !p.StartedAt.IsZero() {
		elapsedSec = int64(time.Since(p.StartedAt).Seconds())
	} else if p.ElapsedSec > 0 {
		elapsedSec = int64(p.ElapsedSec)
	}
	if elapsedSec < 0 {
		elapsedSec = 0
	}

	currentText := "Comparando metadados entre origem e destino (nenhum arquivo está sendo copiado)..."
	if p.Current != "" {
		cur := p.Current
		if len(cur) > 110 {
			cur = "..." + cur[len(cur)-107:]
		}
		currentText = "Verificando agora: " + cur
	}

	return roundedPanel(gtx, u.pal.surface, fgWithAlpha(u.pal.primary, 0x80), unit.Dp(12), 1.5, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return pulsingDot(gtx, unit.Dp(12), u.pal.primary)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(u.sectionHeading("Analisando arquivos (prévia incremental)")),
								layout.Rigid(u.captionText("Escaneando diferenças antes de iniciar a cópia em memória.", u.pal.textMuted)),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.pill(gtx, u.pal.surfaceAlt, u.pal.textSec, formatDuration(elapsedSec))
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.pillWithIcon(gtx, u.pal.primarySoft, u.pal.primary, icoSearch, "Analisando")
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return indeterminateProgressBar(gtx, unit.Dp(10), u.pal.track, u.pal.primary)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.metricTile(gtx, "Verificados", formatCount(p.Checked))
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.metricTile(gtx, "A copiar", formatCount(p.Transfers))
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.metricTile(gtx, "Volume pendente", formatBytes(p.TotalBytes))
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.metricTile(gtx, "Tempo decorrido", formatDuration(elapsedSec))
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				layout.Rigid(u.captionText(currentText, u.pal.textMuted)),
			)
		})
	})
}

func (u *windowUI) previewCard(gtx layout.Context, prev engine.PreviewResult) layout.Dimensions {
	summary := fmt.Sprintf("%s arquivos a copiar · %s · %s já sincronizados/pulados",
		formatCount(prev.Transfers), formatBytes(prev.TotalBytes), formatCount(prev.Checked))
	if prev.DestQuotaKnown {
		summary += fmt.Sprintf(" · %s livres no destino", formatBytes(prev.DestFreeBytes))
	}

	return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
		items := []layout.FlexChild{
			layout.Rigid(u.sectionHeaderWithIcon(icoSearch, u.pal.primarySoft, u.pal.primary, "Prévia incremental", summary)),
		}
		if prev.InsufficientSpace {
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.banner(gtx, u.pal.dangerSoft, u.pal.danger, "Espaço insuficiente no destino para todos os arquivos pendentes.", nil, nil)
				}),
			)
		}
		if prev.Transfers == 0 && prev.Errors == 0 {
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.banner(gtx, u.pal.successSoft, u.pal.success, "Tudo já está atualizado no destino. Nenhum arquivo precisa ser copiado.", nil, nil)
				}),
			)
		} else if len(prev.Items) > 0 {
			limit := len(prev.Items)
			if limit > 200 {
				limit = 200
			}
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.Y = gtx.Dp(200)
						return material.List(u.theme, &u.previewList).Layout(gtx, limit, func(gtx layout.Context, i int) layout.Dimensions {
							it := prev.Items[i]
							return layout.Inset{Bottom: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
									layout.Flexed(1, u.captionText(it.Path, u.pal.textSec)),
									layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
									layout.Rigid(u.captionText(formatBytes(it.Size), u.pal.textMuted)),
								)
							})
						})
					})
				}),
			)
			if prev.Truncated || len(prev.Items) > limit {
				items = append(items, layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout), layout.Rigid(u.captionText("... prévia truncada; todos os arquivos serão processados.", u.pal.textMuted)))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
	})
}

func (u *windowUI) progressCard(gtx layout.Context, job engine.JobProgress) layout.Dimensions {
	frac := jobFraction(job)
	isPausedLive := job.State == "paused" && job.CanResume

	badgeBG, badgeFG, badgeLabel, badgeIcon := u.pal.primarySoft, u.pal.primary, "Em streaming", icoZap
	barColor := u.pal.primary
	isVerifying := job.State == "running" && frac <= 0.001
	if isVerifying {
		badgeLabel = "Verificando"
	}
	switch job.State {
	case "completed":
		badgeBG, badgeFG, badgeLabel, badgeIcon = u.pal.successSoft, u.pal.success, "Concluída", icoCheck
		barColor = u.pal.success
	case "paused":
		badgeBG, badgeFG, badgeLabel, badgeIcon = u.pal.warnSoft, u.pal.warn, "Pausada", icoPause
		if isPausedLive {
			badgeLabel = "Pausada (memória)"
		}
		barColor = u.pal.warn
	case "failed":
		badgeBG, badgeFG, badgeLabel, badgeIcon = u.pal.dangerSoft, u.pal.danger, "Falhou", icoClose
		barColor = u.pal.danger
	}

	etaText := "—"
	if job.ETA != nil && *job.ETA >= 0 && !isPausedLive {
		etaText = formatDuration(*job.ETA)
	}

	return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
		items := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.sectionHeaderWithIcon(badgeIcon, badgeBG, badgeFG, "Transferência em streaming (RAM)", fmt.Sprintf("%s → %s", pathOrRoot(job.SourcePath), pathOrRoot(job.DestinationPath)))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if job.State != "running" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return pulsingDot(gtx, unit.Dp(10), barColor)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if isVerifying {
							lbl := material.Subtitle1(u.theme, "Verificando...")
							lbl.Font.Weight = font.Bold
							lbl.Color = barColor
							lbl.TextSize = unit.Sp(16)
							return lbl.Layout(gtx)
						}
						lbl := material.H5(u.theme, fmt.Sprintf("%.1f%%", frac*100))
						lbl.Font.Weight = font.Bold
						lbl.Color = barColor
						lbl.TextSize = unit.Sp(22)
						return lbl.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.pillWithIcon(gtx, badgeBG, badgeFG, badgeIcon, badgeLabel)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return animatedProgressBar(gtx, frac, unit.Dp(12), u.pal.track, barColor, job.State == "running")
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
			// 4 metric tiles
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.metricTile(gtx, "Transferido", fmt.Sprintf("%s / %s", formatBytes(job.Bytes), formatBytes(job.TotalBytes)))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.metricTile(gtx, "Velocidade", formatBytes(int64(job.Speed))+"/s")
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.metricTile(gtx, "Tempo restante", etaText)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.metricTile(gtx, "Arquivos / Pulados", fmt.Sprintf("%s/%s · %s", formatCount(job.Transfers), formatCount(job.TotalTransfers), formatCount(job.Checks)))
					}),
				)
			}),
		}

		if isPausedLive {
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.banner(gtx, u.pal.warnSoft, u.pal.warn, "Processo congelado em memória. Clique em 'Retomar migração' para continuar exatamente de onde parou.", nil, nil)
				}),
			)
		} else if job.State == "running" && job.TotalBytes == 0 && job.Checks > 0 {
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				layout.Rigid(u.captionText(fmt.Sprintf("Verificando arquivos já migrados (%s já sincronizados e pulados)...", formatCount(job.Checks)), u.pal.textMuted)),
			)
		}
		if job.Checks > 0 {
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
				layout.Rigid(u.captionText(fmt.Sprintf("Progresso geral: %s já no destino + %s copiados nesta sessão · %d erros", formatCount(job.Checks), formatCount(job.Transfers), job.Errors), u.pal.textSec)),
			)
		}
		if job.LastError != "" && job.State != "completed" && !isPausedLive {
			bg, fg := u.pal.warnSoft, u.pal.warn
			if job.State == "failed" {
				bg, fg = u.pal.dangerSoft, u.pal.danger
			}
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.banner(gtx, bg, fg, job.LastError, nil, nil)
				}),
			)
		}
		if len(job.Active) > 0 {
			items = append(items,
				layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
				layout.Rigid(u.labelText("STREAMS ATIVOS", u.pal.textMuted, unit.Sp(11), font.SemiBold)),
				layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
			)
			for _, a := range job.Active {
				act := a
				items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Flexed(1, u.captionText(act.Name, u.pal.text)),
										layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
										layout.Rigid(u.captionText(fmt.Sprintf("%d%% · %s/s", act.Percentage, formatBytes(int64(act.Speed))), u.pal.textMuted)),
									)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(5)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return animatedProgressBar(gtx, float32(act.Percentage)/100.0, unit.Dp(5), u.pal.track, barColor, job.State == "running")
								}),
							)
						})
					})
				}))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
	})
}

// --- Page 2: Contas (Connection Manager) ---

func (u *windowUI) accountsPage(gtx layout.Context, view uiState) layout.Dimensions {
	var oneDriveDrives, otherDrives []engine.DetectedDrive
	hasVirtualGDrive := false
	for _, d := range view.detectedDrives {
		if d.Kind == "onedrive-local" {
			oneDriveDrives = append(oneDriveDrives, d)
			continue
		}
		if d.Kind == "google-virtual" {
			hasVirtualGDrive = true
		}
		otherDrives = append(otherDrives, d)
	}
	hasManualID := strings.TrimSpace(u.customClientID.Text()) != ""
	canConnectGoogle := view.engineStatus.Available && !view.connecting && !view.busy && (view.hasGoogleCreds || hasManualID)
	canConnectMS := view.engineStatus.Available && !view.connecting && !view.busy

	children := []layout.FlexChild{
		layout.Rigid(u.pageTitle("Contas", "Conecte OneDrive e Google Drive sem complicação e acompanhe o espaço disponível.")),
		layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
	}

	if view.connecting {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.banner(gtx, u.pal.warnSoft, u.pal.warn, "Complete a autorização na aba aberta no navegador...", &u.cancelConnect, u.doCancelConnect)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		)
	}

	// 2-column connect cards with real brand logos
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				// Left: OneDrive
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
						items := []layout.FlexChild{
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return drawProviderLogo(gtx, engine.ProviderMicrosoft, unit.Dp(32))
									}),
									layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(u.sectionHeading("Microsoft OneDrive")),
											layout.Rigid(u.captionText("Login direto em 1 clique pelo navegador", u.pal.textMuted)),
										)
									}),
								)
							}),
							layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
							layout.Rigid(u.mutedText("Conecta pela conta Microsoft oficial, sem precisar criar Client ID.")),
							layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.primaryBtnIcon(gtx, &u.connectMS, icoPlus, "Conectar OneDrive", canConnectMS, func() {
									u.doConnect(engine.ProviderMicrosoft)
								})
							}),
						}
						for _, d := range oneDriveDrives {
							drv := d
							btn := u.clickable(u.detectedClicks, "od:"+drv.Path)
							items = append(items,
								layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return drawIcon(gtx, icoFolder, unit.Dp(18), u.pal.oneDrive)
											}),
											layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
											layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
												return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
													layout.Rigid(u.labelText(drv.Label, u.pal.text, unit.Sp(12.5), font.SemiBold)),
													layout.Rigid(u.captionText(drv.Path, u.pal.textMuted)),
												)
											}),
											layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return u.softBtnIcon(gtx, btn, icoPlus, "Adicionar", !view.busy, func() { u.doAddLocal(drv.Label, drv.Path) })
											}),
										)
									})
								}),
							)
						}
						return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx, items...)
					})
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
				// Right: Google Drive (segmented mode)
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
						items := []layout.FlexChild{
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return drawProviderLogo(gtx, engine.ProviderGoogle, unit.Dp(32))
									}),
									layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(u.sectionHeading("Google Drive")),
											layout.Rigid(u.captionText("Nuvem direta (JSON) ou Drive Virtual", u.pal.textMuted)),
										)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !view.hasGoogleCreds {
											return layout.Dimensions{}
										}
										return u.pillWithIcon(gtx, u.pal.successSoft, u.pal.success, icoCheck, "JSON salvo")
									}),
								)
							}),
							layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.segmentedControl(gtx, []segOption{
									{label: "Nuvem Direta (JSON)", active: view.googleTab == 0, click: &u.segGoogleCloud, action: func() {
										u.setState(func(s *uiState) { s.googleTab = 0 })
									}},
									{label: "Drive Virtual (Zero ID)", active: view.googleTab == 1, click: &u.segGoogleVirtual, action: func() {
										u.setState(func(s *uiState) { s.googleTab = 1 })
									}},
								})
							}),
							layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
						}

						if view.googleTab == 0 {
							pillBG, pillFG, pillIcon, pillText := u.pal.warnSoft, u.pal.warn, icoKey, "Importe client_secret_*.json (1 vez) para evitar Erro 403"
							if view.hasGoogleCreds {
								pillBG, pillFG, pillIcon = u.pal.successSoft, u.pal.success, icoCheck
								pillText = "Credencial: " + view.googleClientPreview
							}
							items = append(items,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.pillWithIcon(gtx, pillBG, pillFG, pillIcon, pillText)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
								layout.Rigid(u.captionText("1. Google Cloud Console → ative Drive API → OAuth Desktop → baixe .json.", u.pal.textMuted)),
								layout.Rigid(u.captionText("2. Importe o arquivo .json abaixo (salvo localmente para sempre).", u.pal.textMuted)),
								layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.primaryBtnIcon(gtx, &u.connectGoogle, icoPlus, "Conectar Google", canConnectGoogle, func() {
												u.doConnect(engine.ProviderGoogle)
											})
										}),
										layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.softBtnIcon(gtx, &u.pickGoogleJSONBtn, icoFolder, "Selecionar .json", !view.busy, u.doPickGoogleJSON)
										}),
									)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									row := []layout.FlexChild{
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.secondaryBtnIcon(gtx, &u.openGoogleConsoleBtn, icoExternal, "Abrir Cloud Console", true, func() {
												u.openURL("https://console.cloud.google.com/apis/credentials")
											})
										}),
									}
									if view.hasGoogleCreds {
										row = append(row,
											layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return u.dangerBtnIcon(gtx, &u.clearGoogleJSONBtn, icoTrash, "Remover JSON", !view.busy, u.doClearGoogleJSON)
											}),
										)
									}
									return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, row...)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									lbl := "Colar JSON ou Client ID manualmente"
									if view.showAdvanced {
										lbl = "Ocultar campos manuais"
									}
									return u.textLink(gtx, &u.toggleAdvanced, lbl, u.pal.textMuted, func() {
										u.setState(func(s *uiState) { s.showAdvanced = !s.showAdvanced })
									})
								}),
							)
							if view.showAdvanced {
								items = append(items,
									layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return roundedPanel(gtx, u.pal.surfaceAlt, u.pal.borderStrong, unit.Dp(8), 1, func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints.Min.Y = gtx.Dp(64)
											gtx.Constraints.Max.Y = gtx.Dp(120)
											return layout.UniformInset(unit.Dp(10)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												ed := material.Editor(u.theme, &u.googleJSONEditor, "Cole o JSON client_secret_*.json aqui")
												ed.Color = u.pal.text
												ed.HintColor = u.pal.textMuted
												ed.TextSize = unit.Sp(12.5)
												return ed.Layout(gtx)
											})
										})
									}),
									layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.primaryBtnIcon(gtx, &u.saveGoogleJSONBtn, icoCheck, "Salvar JSON", !view.busy, u.doSaveGoogleJSON)
									}),
									layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
									layout.Rigid(u.editorBox(&u.customClientID, "Client ID (opcional)")),
									layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
									layout.Rigid(u.editorBox(&u.customSecret, "Client Secret (opcional)")),
								)
							}
						} else {
							items = append(items,
								layout.Rigid(u.mutedText(`Monte o Google Drive em modo "Transmitir arquivos" (G:\Meu Drive) sem ocupar disco.`)),
								layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
							)
							for _, d := range otherDrives {
								drv := d
								btn := u.clickable(u.detectedClicks, drv.Path)
								items = append(items,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
											return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return drawProviderLogo(gtx, engine.ProviderLocal, unit.Dp(22))
												}),
												layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
												layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
													return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
														layout.Rigid(u.labelText(drv.Label, u.pal.text, unit.Sp(12.5), font.SemiBold)),
														layout.Rigid(u.captionText(drv.Path, u.pal.textMuted)),
													)
												}),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return u.softBtnIcon(gtx, btn, icoPlus, "Adicionar", !view.busy, func() { u.doAddLocal(drv.Label, drv.Path) })
												}),
											)
										})
									}),
									layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
								)
							}
							items = append(items,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									row := []layout.FlexChild{
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.secondaryBtnIcon(gtx, &u.refreshDetectBtn, icoRefresh, "Atualizar detecção", !view.busy, func() {
												u.runTask("Verificando unidades...", u.refreshStatus)
											})
										}),
									}
									if !hasVirtualGDrive {
										row = append(row,
											layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return u.softBtnIcon(gtx, &u.downloadGDriveBtn, icoDownload, "Baixar Google Drive p/ PC", true, func() {
													u.openURL("https://www.google.com/drive/download/")
												})
											}),
										)
									}
									return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, row...)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Flexed(1, u.editorBox(&u.localPathEditor, `Caminho (ex: G:\Meu Drive)`)),
										layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.secondaryBtnIcon(gtx, &u.pickFolderBtn, icoFolder, "Procurar...", !view.busy, u.doPickFolder)
										}),
										layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.primaryBtnIcon(gtx, &u.addLocalBtn, icoPlus, "Adicionar", !view.busy, func() {
												u.doAddLocal("", u.localPathEditor.Text())
											})
										}),
									)
								}),
							)
						}
						return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx, items...)
					})
				}),
			)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
		// Connected accounts list
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
				items := []layout.FlexChild{
					layout.Rigid(u.sectionHeaderWithIcon(icoCloud, u.pal.oneDriveSoft, u.pal.oneDrive, "Contas conectadas", "")),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
				}
				if len(view.accounts) == 0 {
					items = append(items, layout.Rigid(u.mutedText("Nenhuma conta conectada ainda.")))
				} else {
					for i, a := range view.accounts {
						acc := a
						if i > 0 {
							items = append(items, layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout))
						}
						items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.accountCardRow(gtx, view, acc)
						}))
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
			})
		}),
	)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *windowUI) accountCardRow(gtx layout.Context, view uiState, acc engine.Account) layout.Dimensions {
	bg, fg, pLabel := u.providerBadgeColors(acc.Provider)
	quotaText := "Espaço não informado"
	if acc.Quota.Known {
		quotaText = fmt.Sprintf("%s livres de %s", formatBytes(acc.Quota.Free), formatBytes(acc.Quota.Total))
	}
	sub := quotaText
	if acc.Provider == engine.ProviderLocal && acc.LocalPath != "" {
		sub = acc.LocalPath + " · " + quotaText
	}
	qBtn := u.clickable(u.quotaClicks, acc.ID)
	rBtn := u.clickable(u.removeClicks, acc.ID)

	return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drawProviderLogo(gtx, acc.Provider, unit.Dp(28))
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				rows := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.labelText(cleanAccountLabel(acc), u.pal.text, unit.Sp(14), font.SemiBold)),
							layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.pill(gtx, bg, fg, pLabel)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout),
					layout.Rigid(u.captionText(sub, u.pal.textMuted)),
				}
				if acc.Quota.Known && acc.Quota.Total > 0 {
					frac := float32(acc.Quota.Used) / float32(acc.Quota.Total)
					barCol := u.pal.primary
					if frac > 0.85 {
						barCol = u.pal.warn
					}
					rows = append(rows,
						layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if gtx.Constraints.Max.X > gtx.Dp(260) {
								gtx.Constraints.Max.X = gtx.Dp(260)
							}
							return progressBar(gtx, frac, unit.Dp(6), u.pal.track, barCol)
						}),
					)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.secondaryBtnIcon(gtx, qBtn, icoRefresh, "Atualizar", !view.busy, func() { u.doRefreshQuota(acc.ID) })
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.dangerBtnIcon(gtx, rBtn, icoTrash, "Remover", !view.busy, func() { u.doRemoveAccount(acc.ID) })
			}),
		)
	})
}

// --- Page 3: Histórico ---

func (u *windowUI) historyPage(gtx layout.Context, view uiState) layout.Dimensions {
	var cAll, cDone, cPaused, cFailed int
	filtered := make([]engine.HistoryRecord, 0, len(view.history))
	for _, h := range view.history {
		cAll++
		switch h.State {
		case "completed":
			cDone++
		case "paused":
			cPaused++
		case "failed":
			cFailed++
		}
		if view.historyFilter == 0 ||
			(view.historyFilter == 1 && h.State == "completed") ||
			(view.historyFilter == 2 && h.State == "paused") ||
			(view.historyFilter == 3 && h.State == "failed") {
			filtered = append(filtered, h)
		}
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.pageTitle("Histórico", "Revise execuções anteriores e retome migrações interrompidas em 1 clique.")),
		layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.segmentedControl(gtx, []segOption{
				{label: fmt.Sprintf("Todas (%d)", cAll), active: view.historyFilter == 0, click: &u.segHistAll, action: func() {
					u.setState(func(s *uiState) { s.historyFilter = 0 })
				}},
				{label: fmt.Sprintf("Concluídas (%d)", cDone), active: view.historyFilter == 1, click: &u.segHistDone, action: func() {
					u.setState(func(s *uiState) { s.historyFilter = 1 })
				}},
				{label: fmt.Sprintf("Pausadas (%d)", cPaused), active: view.historyFilter == 2, click: &u.segHistPaused, action: func() {
					u.setState(func(s *uiState) { s.historyFilter = 2 })
				}},
				{label: fmt.Sprintf("Falhas (%d)", cFailed), active: view.historyFilter == 3, click: &u.segHistFailed, action: func() {
					u.setState(func(s *uiState) { s.historyFilter = 3 })
				}},
			})
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
				items := make([]layout.FlexChild, 0, len(filtered)*2+1)
				if len(view.history) == 0 {
					items = append(items, layout.Rigid(u.mutedText("Nenhuma migração executada ainda.")))
				} else if len(filtered) == 0 {
					items = append(items, layout.Rigid(u.mutedText("Nenhuma execução encontrada neste filtro.")))
				} else {
					for i, h := range filtered {
						rec := h
						if i > 0 {
							items = append(items, layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout))
						}
						items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.historyRow(gtx, view, rec, "h:")
						}))
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
			})
		}),
	)
}

func inferProvider(accountID, label string) string {
	id := strings.ToLower(accountID)
	lbl := strings.ToLower(label)
	switch {
	case strings.HasPrefix(id, "gdrive_") || strings.Contains(lbl, "google drive"):
		return engine.ProviderGoogle
	case strings.HasPrefix(id, "onedrive_") || strings.Contains(lbl, "onedrive"):
		return engine.ProviderMicrosoft
	default:
		return engine.ProviderLocal
	}
}

func (u *windowUI) historyRow(gtx layout.Context, view uiState, rec engine.HistoryRecord, prefix string) layout.Dimensions {
	btn := u.clickable(u.historyClicks, prefix+rec.ID)
	badgeBG, badgeFG, badgeIcon, badgeTxt := u.pal.primarySoft, u.pal.primary, icoZap, rec.State
	switch rec.State {
	case "completed":
		badgeBG, badgeFG, badgeIcon, badgeTxt = u.pal.successSoft, u.pal.success, icoCheck, "Concluída"
	case "paused":
		badgeBG, badgeFG, badgeIcon, badgeTxt = u.pal.warnSoft, u.pal.warn, icoPause, "Pausada"
	case "failed":
		badgeBG, badgeFG, badgeIcon, badgeTxt = u.pal.dangerSoft, u.pal.danger, icoClose, "Falhou"
	}

	srcProv := inferProvider(rec.SourceAccount, rec.SourceLabel)
	dstProv := inferProvider(rec.DestinationAccount, rec.DestinationLabel)
	detail := fmt.Sprintf("%s · %s → %s · %s copiados · %s pulados · %s",
		rec.FinishedAt.Local().Format("02/01/2006 15:04"),
		pathOrRoot(rec.SourcePath), pathOrRoot(rec.DestinationPath),
		formatCount(rec.CopiedFiles), formatCount(rec.SkippedChecks), formatBytes(rec.BytesCopied))

	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.pillWithIcon(gtx, badgeBG, badgeFG, badgeIcon, badgeTxt)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawProviderLogo(gtx, srcProv, unit.Dp(18))
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(5)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawIcon(gtx, icoArrowRight, unit.Dp(13), u.pal.textMuted)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(5)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawProviderLogo(gtx, dstProv, unit.Dp(18))
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.labelText(fmt.Sprintf("%s  →  %s", cleanRawLabel(rec.SourceLabel), cleanRawLabel(rec.DestinationLabel)), u.pal.text, unit.Sp(13.5), font.SemiBold)),
						layout.Rigid(u.captionText(detail, u.pal.textMuted)),
					)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.softBtnIcon(gtx, btn, icoRefresh, "Retomar / Repetir", !view.busy, func() {
						u.sourceAccount.Value = rec.SourceAccount
						u.destAccount.Value = rec.DestinationAccount
						if rec.Mode != "" {
							u.syncMode.Value = rec.Mode
						}
						u.setState(func(s *uiState) {
							s.sourcePath = rec.SourcePath
							s.destPath = rec.DestinationPath
							s.page = 1
							s.hasPreview = false
						})
						u.doPreview()
					})
				}),
			)
		}),
	}
	if rec.State == "failed" && rec.LastError != "" {
		errTxt := rec.LastError
		if len(errTxt) > 220 {
			errTxt = errTxt[:220] + "..."
		}
		rows = append(rows,
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(u.captionText(errTxt, u.pal.danger)),
		)
	}
	return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

// --- Page 4: Configurações ---

func (u *windowUI) settingsPage(gtx layout.Context, view uiState) layout.Dimensions {
	googleStatus := "Nenhuma credencial importada"
	if view.hasGoogleCreds {
		googleStatus = "Credencial salva: " + view.googleClientPreview
	}
	themeIcon := icoSun
	if !u.pal.dark {
		themeIcon = icoMoon
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.pageTitle("Configurações", "Aparência, motor de streaming, credenciais e informações do produto.")),
		layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
		// Appearance
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.sectionHeaderWithIcon(themeIcon, u.pal.primarySoft, u.pal.primary, "Aparência", "A escolha de tema é salva automaticamente e sincronizada com a barra do Windows.")),
					layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.segmentedControl(gtx, []segOption{
							{label: "Escuro", active: u.pal.dark, click: &u.segThemeDark, action: func() { u.doSetTheme("dark") }},
							{label: "Claro", active: !u.pal.dark, click: &u.segThemeLight, action: func() { u.doSetTheme("light") }},
						})
					}),
				)
			})
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		// Dependencies & Engine
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.dependenciesCard(gtx, view)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		// Google Cloud credentials
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
				row := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.softBtnIcon(gtx, &u.pickGoogleJSONBtn, icoFolder, "Importar arquivo .json", !view.busy, u.doPickGoogleJSON)
					}),
				}
				if view.hasGoogleCreds {
					row = append(row,
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.dangerBtnIcon(gtx, &u.clearGoogleJSONBtn, icoTrash, "Remover credencial", !view.busy, u.doClearGoogleJSON)
						}),
					)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.sectionHeaderWithIcon(icoKey, u.pal.googleSoft, u.pal.google, "Credencial Google Cloud", googleStatus)),
					layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, row...)
					}),
				)
			})
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		// History management (2-click safe clear)
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
				sub := fmt.Sprintf("%d registros salvos. Contas, credenciais e preferências nunca são apagadas.", len(view.history))
				actionRow := []layout.FlexChild{}
				if view.clearHistArmed {
					actionRow = append(actionRow,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.dangerBtnIcon(gtx, &u.confirmClearHistBtn, icoTrash, "Confirmar limpeza", !view.busy, u.doClearHistory)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.secondaryBtn(gtx, &u.cancelClearHistBtn, "Cancelar", true, func() {
								u.setState(func(s *uiState) { s.clearHistArmed = false })
							})
						}),
					)
				} else {
					actionRow = append(actionRow,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.dangerBtnIcon(gtx, &u.clearHistBtn, icoTrash, "Limpar histórico", !view.busy && len(view.history) > 0, func() {
								u.setState(func(s *uiState) { s.clearHistArmed = true })
							})
						}),
					)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.sectionHeaderWithIcon(icoHistory, u.pal.warnSoft, u.pal.warn, "Histórico de migrações", sub)),
					layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, actionRow...)
					}),
				)
			})
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
		// About
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.sectionHeaderWithIcon(icoShield, u.pal.primarySoft, u.pal.primary, "Sobre o One2Drive", "One2Drive v1.0.0 — Migração Inteligente em Nuvem")),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(u.mutedText("• Streaming direto em memória RAM (baixo uso de disco, sem arquivos temporários).")),
					layout.Rigid(u.mutedText("• Originais nunca são apagados na origem nem no destino.")),
					layout.Rigid(u.mutedText("• Pausa e retomada real em memória sem re-varredura.")),
					layout.Rigid(u.mutedText("• API interna isolada em loopback (127.0.0.1) autenticada por token de sessão.")),
				)
			})
		}),
	)
}

func (u *windowUI) hasMissingRequiredDeps(view uiState) bool {
	for _, d := range view.dependencies {
		if d.Required && !d.Installed {
			return true
		}
	}
	return false
}

func (u *windowUI) missingDepsBanner(gtx layout.Context, view uiState) layout.Dimensions {
	var missingNames []string
	var hints []string
	canAutoInstall := false
	for _, d := range view.dependencies {
		if d.Required && !d.Installed {
			missingNames = append(missingNames, d.Name)
			if d.CanInstall {
				canAutoInstall = true
			}
			if d.Hint != "" {
				hints = append(hints, d.Hint)
			}
		}
	}
	title := "Dependência obrigatória ausente"
	if len(missingNames) > 0 {
		title += ": " + strings.Join(missingNames, ", ")
	}
	desc := "Instale em 1 clique para liberar login nas nuvens e migrações em RAM."
	if len(hints) > 0 {
		desc = strings.Join(hints, " ")
	}
	return roundedPanel(gtx, u.pal.warnSoft, fgWithAlpha(u.pal.warn, 0x70), unit.Dp(12), 1.5, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: unit.Dp(16), Right: unit.Dp(16), Top: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return iconTile(gtx, icoDownload, unit.Dp(34), unit.Dp(17), fgWithAlpha(u.pal.warn, 0x30), u.pal.warn)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.labelText(title, u.pal.warn, unit.Sp(13.5), font.SemiBold)),
						layout.Rigid(layout.Spacer{Height: unit.Dp(2)}.Layout),
						layout.Rigid(u.captionText(desc, u.pal.textSec)),
					)
				}),
			}
			if canAutoInstall {
				children = append(children,
					layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.primaryBtnIcon(gtx, &u.installMissingDepsBtn, icoDownload, "Instalar dependências", !view.busy, func() {
							u.doInstallDependency("rclone")
						})
					}),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (u *windowUI) dependenciesCard(gtx layout.Context, view uiState) layout.Dimensions {
	hasAutoMissing := false
	for _, d := range view.dependencies {
		if d.CanInstall && !d.Installed {
			hasAutoMissing = true
			break
		}
	}
	return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
		headerActions := []layout.FlexChild{
			layout.Flexed(1, u.sectionHeaderWithIcon(icoDownload, u.pal.successSoft, u.pal.success, "Dependências & Motor", "Verifique e instale os componentes usados pelo One2Drive.")),
			layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.secondaryBtnIcon(gtx, &u.refreshDepsBtn, icoRefresh, "Verificar", !view.busy, func() {
					u.runTask("Verificando dependências...", u.refreshStatus)
				})
			}),
		}
		if hasAutoMissing {
			headerActions = append(headerActions,
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.primaryBtnIcon(gtx, &u.installEngine, icoDownload, "Instalar faltantes", !view.busy, func() {
						u.doInstallDependency("all")
					})
				}),
			)
		}

		items := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, headerActions...)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
		}

		for i, d := range view.dependencies {
			dep := d
			if i > 0 {
				items = append(items, layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout))
			}
			items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				statusBG, statusFG, statusIcon, statusTxt := u.pal.warnSoft, u.pal.warn, icoDownload, "Ausente"
				if dep.Installed {
					statusBG, statusFG, statusIcon, statusTxt = u.pal.successSoft, u.pal.success, icoCheck, "Instalada"
				} else if !dep.Required {
					statusBG, statusFG, statusIcon, statusTxt = u.pal.surface, u.pal.textMuted, icoFolder, "Opcional"
				}
				reqTxt := "Opcional"
				if dep.Required {
					reqTxt = "Obrigatória"
				}
				detail := dep.Description
				if dep.Version != "" && dep.Path != "" {
					detail += " · " + dep.Version + " (" + dep.Path + ")"
				} else if dep.Path != "" {
					detail += " · " + dep.Path
				}
				if !dep.Installed && dep.Hint != "" {
					detail += " · " + dep.Hint
				}
				clk := u.clickable(u.depClicks, dep.ID)

				return u.insetPanel(gtx, func(gtx layout.Context) layout.Dimensions {
					row := []layout.FlexChild{
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(u.labelText(dep.Name, u.pal.text, unit.Sp(13.5), font.SemiBold)),
										layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.pillWithIcon(gtx, statusBG, statusFG, statusIcon, statusTxt)
										}),
										layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.pill(gtx, u.pal.surface, u.pal.textMuted, reqTxt)
										}),
									)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(3)}.Layout),
								layout.Rigid(u.captionText(detail, u.pal.textMuted)),
							)
						}),
					}
					if dep.CanInstall {
						label := dep.ActionLabel
						if label == "" {
							label = "Instalar agora"
							if dep.Installed {
								label = "Atualizar"
							}
						}
						row = append(row, layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout))
						if dep.Installed {
							row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.softBtnIcon(gtx, clk, icoDownload, label, !view.busy, func() {
									u.doInstallDependency(dep.ID)
								})
							}))
						} else {
							row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.primaryBtnIcon(gtx, clk, icoDownload, label, !view.busy, func() {
									u.doInstallDependency(dep.ID)
								})
							}))
						}
					} else if !dep.Installed && dep.ActionURL != "" {
						label := dep.ActionLabel
						if label == "" {
							label = "Baixar oficial"
						}
						row = append(row,
							layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.secondaryBtnIcon(gtx, clk, icoExternal, label, true, func() {
									u.openURL(dep.ActionURL)
								})
							}),
						)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
				})
			}))
		}

		items = append(items,
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Rigid(u.hDivider),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.captionText("Pasta de dados: "+view.engineStatus.DataDir, u.pal.textMuted)),
					layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.secondaryBtnIcon(gtx, &u.openDataDirBtn, icoFolder, "Abrir pasta de dados", view.engineStatus.DataDir != "", func() {
							u.openURL(view.engineStatus.DataDir)
						})
					}),
				)
			}),
		)

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
	})
}

func pathOrRoot(p string) string {
	if strings.TrimSpace(p) == "" {
		return "Raiz"
	}
	return "/" + p
}

func jobFraction(job engine.JobProgress) float32 {
	if job.TotalBytes > 0 {
		f := float32(job.Bytes) / float32(job.TotalBytes)
		if f > 1 {
			return 1
		}
		if f < 0 {
			return 0
		}
		return f
	}
	if job.State == "completed" {
		return 1
	}
	return 0
}

func cleanAccountLabel(acc engine.Account) string {
	return cleanRawLabel(acc.Email)
}

func cleanRawLabel(s string) string {
	for _, p := range []string{"OneDrive (OneDrive (", "Google Drive (Google Drive ("} {
		if strings.HasPrefix(s, p) && strings.HasSuffix(s, "))") {
			inner := strings.TrimPrefix(s, p)
			inner = strings.TrimSuffix(inner, "))")
			return inner
		}
	}
	return s
}

func formatCount(n int) string {
	if n < 0 {
		n = 0
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
	}
	for i := rem; i < len(s); i += 3 {
		if len(out) > 0 {
			out = append(out, '.')
		}
		out = append(out, s[i:i+3]...)
	}
	return string(out)
}
