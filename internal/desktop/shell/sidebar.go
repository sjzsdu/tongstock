package shell

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sidebar is the shell's own sidebar. MyGo's ui.Sidebar has no collapsed
// state and always draws the label of an item, so the shell builds its own
// (desktop-shell spec §2 and §8).
func (s *Shell) sidebar(c *ui.Context) {
	target := func() float32 {
		if narrow(c) || !s.sidebarOpen.Get() {
			return SidebarCollapsedWidth
		}
		return SidebarWidth
	}
	// The width moves over 200ms. Where the desktop asks for less motion,
	// the animated value goes to its target at once, as MyGo does.
	width := ui.AnimateTo(target, ui.Animation{Duration: CollapseDuration, Ease: ui.EaseOut})
	collapsed := func() bool { return narrow(c) || !s.sidebarOpen.Get() }

	ui.Column().Style(style.Of(
		style.Width(func() float32 { return width.Get() }),
		style.Height(style.Fill),
		style.Background(colorSidebarBg),
		style.Padding(10),
		style.Gap(2),
		style.NoShrink(true),
	)).Role(ui.RoleListBox).Children(func() {
		s.brandRow(collapsed)
		s.searchBox(collapsed)
		ui.ScrollView().Style(style.Of(style.Grow(1), style.Width(style.Fill))).Children(func() {
			ui.For(
				func() []NavGroup { return navGroups },
				func(g NavGroup) string { return g.Title },
				func(g NavGroup) {
					ui.Show(func() bool { return !collapsed() }, func() {
						ui.Text(g.Title).Style(style.Of(
							style.FontSize(fontSizeGroup),
							style.TextColor(colorTextMuted),
							style.Padding(8, 8, 2, 8),
						))
					})
					for _, item := range g.Items {
						s.navItem(item, collapsed)
					}
				},
			)
		})
		// A narrow window already collapses the sidebar: the button only
		// shows when there is room for both widths.
		ui.Show(func() bool { return !narrow(c) }, func() {
			s.sidebarToggle(collapsed)
		})
	})
}

// sidebarToggle is the button that folds the sidebar to its icons and opens
// it again.
func (s *Shell) sidebarToggle(collapsed func() bool) {
	ui.Button(func() string {
		if collapsed() {
			return "»"
		}
		return "« 收起"
	}).Style(style.Of(
		style.Width(style.Fill),
		style.NoShrink(true),
	)).Tooltip("折叠 / 展开侧栏").OnClick(func() {
		s.sidebarOpen.Set(!s.sidebarOpen.Peek())
	})
}

// narrow reports whether the window's content is too narrow for the sidebar
// to show its labels: it then shows its icons alone.
func narrow(c *ui.Context) bool {
	return c.Size().Get().Width < NarrowWidth
}

// brandRow is the sidebar's first line: the mark of the app and its name,
// which goes back to the first page.
func (s *Shell) brandRow(collapsed func() bool) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Height(40),
		style.Padding(0, 8),
		style.Gap(8),
		style.Align(style.Center),
		style.Radius(8),
		style.Cursor(style.CursorPointer),
	)).OnClick(func() { s.Navigate(RouteHome) }).Children(func() {
		ui.Icon(iconBrand).Style(style.Of(
			style.FontSize(20),
			style.TextColor(colorPrimary),
		))
		ui.Show(func() bool { return !collapsed() }, func() {
			ui.Text("TongStock").Style(style.Of(
				style.FontSize(16),
				style.FontWeight(style.Bold),
				style.TextColor(colorText),
			))
		})
	})
}

// searchBox is the sidebar's search box. It takes a code or a name and
// goes to the stock's page; the issue that mounts that page resolves the
// name and shows what it cannot find beside the box, never in a dialog.
func (s *Shell) searchBox(collapsed func() bool) {
	ui.Show(func() bool { return !collapsed() }, func() {
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(4))).Children(func() {
			ui.TextInput(s.search).
				Placeholder("搜索代码 / 名称").
				OnSubmit(s.submitSearch).
				Label("搜索股票")
			ui.Show(func() bool { return s.searchError.Get() != "" }, func() {
				ui.Text(func() string { return s.searchError.Get() }).Style(style.Of(
					style.FontSize(fontSizeMuted),
					style.TextColor(colorStatusBlocked),
				))
			})
		})
	})
}

// submitSearch takes what the search box holds to the stock's page.
func (s *Shell) submitSearch() {
	code := strings.TrimSpace(s.search.Peek())
	if code == "" {
		s.searchError.Set("请输入股票代码或名称")
		return
	}
	s.searchError.Set("")
	if s.onSearch != nil {
		s.onSearch(code)
		return
	}
	s.Navigate(stockPath(code))
}

// navItem is one entry of the sidebar: its icon, its label, and the badge
// the entry carries.
func (s *Shell) navItem(item NavItem, collapsed func() bool) {
	selected := func() bool { return navPathFor(s.router.Path()) == item.Path }
	index := navIndexOf(item.Path)

	var el ui.Element
	row := ui.Row().Ref(&el).Style(style.Of(
		style.Width(style.Fill),
		style.Height(NavItemHeight),
		style.PaddingY(0),
		style.PaddingX(func() float32 {
			if collapsed() {
				return 4
			}
			return 8
		}),
		style.Gap(func() float32 {
			if collapsed() {
				return 4
			}
			return 8
		}),
		style.Align(style.Center),
		style.Radius(8),
		style.NoShrink(true),
		style.Cursor(style.CursorPointer),
		style.Background(func() style.Color { return navBackground(selected) }),
		// The attributes of a state are constants, so the hover dims the
		// entry rather than painting a background of its own: the accent of
		// the route shown stays.
		style.Hover(style.Opacity(0.85)),
	)).Children(func() {
		ui.Icon(item.Icon).Style(style.Of(
			style.FontSize(17),
			style.TextColor(func() style.Color { return navTextColor(selected) }),
		))
		ui.Show(func() bool { return !collapsed() }, func() {
			ui.Text(item.Title).Style(style.Of(
				style.FontSize(fontSizeBody),
				style.TextColor(func() style.Color { return navTextColor(selected) }),
			))
		})
		ui.Show(func() bool { return !collapsed() }, func() {
			ui.Spacer()
		})
		s.itemBadge(item, selected, collapsed)
	})

	// The entry is a list item of the sidebar, and it takes the keyboard:
	// the arrows move from one entry to the next, as a list of the system
	// does.
	row.Role(ui.RoleOption).
		AccessSelected(selected).
		Focusable().
		OnClick(func() {
			s.navIndex = index
			s.Navigate(item.Path)
		}).
		OnFocus(func(bool) { s.navIndex = index }).
		OnKey(s.navKey)

	s.navElements[item.Path] = el

	// The collapsed entry shows its icon alone, so its name goes into a
	// tooltip.
	ui.TooltipBase(row, func() string {
		if collapsed() {
			return item.Title
		}
		return ""
	}, func(tip ui.Element) {
		tip.Style(style.Of(
			style.Padding(4, 8),
			style.Radius(6),
			style.Background(colorSurface),
			style.BorderColor(colorBorder),
			style.BorderWidth(1),
		))
		ui.Text(item.Title).Style(style.Of(
			style.FontSize(fontSizeMuted),
			style.TextColor(colorText),
		))
	})
}

// navBackground is the background of an entry: the accent when it is the
// route shown, nothing when it is not.
func navBackground(selected func() bool) style.Color {
	if selected() {
		return colorPrimary
	}
	return style.Transparent
}

// navTextColor is the color of the text of an entry.
func navTextColor(selected func() bool) style.Color {
	if selected() {
		return style.Hex("#ffffff")
	}
	return colorText
}

// itemBadge is what an entry carries beside its label: the number of
// positions waiting for an urgent action, and the dot of a running sync.
func (s *Shell) itemBadge(item NavItem, selected, collapsed func() bool) {
	switch item.Path {
	case RoutePositions:
		ui.Errored(func(err error, reset func()) {
			// The state cannot be read: the badge stays away rather than
			// showing a number nobody can trust.
		}, func() {
			ui.Show(func() bool { return s.urgentActions() > 0 }, func() {
				ui.Badge(func() string {
					n := s.urgentActions()
					if collapsed() {
						return strconv.Itoa(n)
					}
					return "紧急动作 " + strconv.Itoa(n)
				}).Style(style.Of(
					style.FontSize(fontSizeMuted),
					style.TextColor(colorStatusBlocked),
				))
			})
		})
	case RouteHome, RouteToday:
		ui.Show(func() bool { return s.syncing() }, func() {
			ui.Box().Style(style.Of(
				style.Width(8),
				style.Height(8),
				style.Radius(999),
				style.Background(func() style.Color {
					if selected() {
						return style.Hex("#ffffff")
					}
					return colorPrimary
				}),
				style.NoShrink(true),
			)).Label("同步中")
		})
	}
}

// urgentActions is how many positions wait for an urgent action.
func (s *Shell) urgentActions() int {
	return s.statusValue().UrgentActions
}

// statusValue is the data state the chrome shows. It reads the value the
// shell fetched; reading it before it lands gives the zero status.
func (s *Shell) statusValue() Status {
	if s.status == nil {
		return Status{}
	}
	return s.status.Get()
}

// syncing tells whether a sync is running now.
func (s *Shell) syncing() bool {
	return s.backend.Syncing().Get()
}

// navKey moves the keyboard from one entry of the sidebar to the next, as
// a list of the system does.
func (s *Shell) navKey(k ui.KeyEvent) bool {
	switch k.Key {
	case ui.KeyDown:
		s.focusNav(s.navIndex + 1)
		return true
	case ui.KeyUp:
		s.focusNav(s.navIndex - 1)
		return true
	case ui.KeyHome:
		s.focusNav(0)
		return true
	case ui.KeyEnd:
		s.focusNav(len(navItems) - 1)
		return true
	case ui.KeyEnter, ui.KeySpace:
		if s.navIndex >= 0 && s.navIndex < len(navItems) {
			s.Navigate(navItems[s.navIndex].Path)
		}
		return true
	}
	return false
}

// focusNav puts the keyboard on the entry at index and gives it the focus.
func (s *Shell) focusNav(index int) {
	if index < 0 {
		index = 0
	}
	if index >= len(navItems) {
		index = len(navItems) - 1
	}
	s.navIndex = index
	if el, ok := s.navElements[navItems[index].Path]; ok {
		el.Focus()
	}
}

// navIndexOf returns the place of the entry at path among the entries of
// the sidebar, -1 when there is none.
func navIndexOf(path string) int {
	for i, it := range navItems {
		if it.Path == path {
			return i
		}
	}
	return -1
}
