// Atomic Package Manager
// Copyright (C) 2025 Дмитрий Удалов dmitry@udalov.online
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <http://www.gnu.org/licenses/>.

package dialog

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"altlinux.space/alt-atomic/apm/internal/common/app"
	_package "altlinux.space/alt-atomic/apm/internal/common/apt/package"
	"altlinux.space/alt-atomic/apm/internal/common/helper"
	"altlinux.space/alt-atomic/apm/internal/common/reply"
	aptLib "altlinux.space/alt-atomic/apm/pkg/apt/lib"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type Action int

const (
	ActionInstall Action = iota
	ActionRemove
	ActionMultiInstall
	ActionUpgrade
	ActionDownload
)

var choices []string

type model struct {
	pkg            []_package.Package
	pckChange      aptLib.PackageChanges
	cursor         int
	choice         string
	vp             viewport.Model
	width, height  int
	darkBackground bool
	canceled       bool
	choiceType     Action
	appConfig      *app.Config
}

// NewDialog запускает диалог отображения информации о пакете с выбором действия.
func NewDialog(appConfig *app.Config, packageInfo []_package.Package, packageChange aptLib.PackageChanges, action Action) (bool, error) {
	if !reply.IsInteractive(appConfig) {
		return true, nil
	}

	switch action {
	case ActionMultiInstall:
		choices = []string{app.T_("Edit"), app.T_("Abort")}
	case ActionInstall:
		choices = []string{app.T_("Install"), app.T_("Abort")}
	case ActionRemove:
		choices = []string{app.T_("Remove"), app.T_("Abort")}
	case ActionUpgrade:
		choices = []string{app.T_("Upgrade"), app.T_("Abort")}
	case ActionDownload:
		choices = []string{app.T_("Download"), app.T_("Abort")}
	}

	m := model{
		pkg:            packageInfo,
		pckChange:      packageChange,
		vp:             viewport.New(),
		darkBackground: true,
		choiceType:     action,
		appConfig:      appConfig,
	}
	m.vp.SetHorizontalStep(0)
	m.resize(80, 24)
	p := tea.NewProgram(m,
		tea.WithOutput(os.Stdout),
		tea.WithoutSignalHandler())
	finalModel, err := p.Run()
	if err != nil {
		app.Log.Errorf(app.T_("Error starting TEA: %v"), err)
		return false, err
	}

	if m, ok := finalModel.(model); ok {
		if m.canceled || m.choice == "" {
			return false, errors.New(app.T_("Operation cancelled"))
		}

		return m.choice == app.T_("Install") || m.choice == app.T_("Remove") || m.choice == app.T_("Edit") || m.choice == app.T_("Upgrade") || m.choice == app.T_("Download"), nil
	}

	return false, errors.New(app.T_("Operation cancelled"))
}

func (m model) Init() tea.Cmd {
	return tea.RequestBackgroundColor
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.BackgroundColorMsg:
		m.darkBackground = msg.IsDark()
		m.vp.SetContent(m.buildContent())
		return m, nil

	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		return m, nil

	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc", "q", "ctrl+c":
			m.canceled = true
			return m, tea.Quit

		// Завершение выбора
		case "enter":
			m.choice = choices[m.cursor]
			return m, tea.Quit

		// Навигация по меню с помощью стрелок
		case "up", "k":
			m.cursor--
			if m.cursor < 0 {
				m.cursor = len(choices) - 1
			}
			return m, nil

		case "down", "j":
			m.cursor++
			if m.cursor >= len(choices) {
				m.cursor = 0
			}
			return m, nil

		// Прокрутка viewport
		case "pgup", "ctrl+up":
			m.vp.ScrollUp(5)
			return m, nil

		case "pgdown", "ctrl+down":
			m.vp.ScrollDown(5)
			return m, nil

		// Перемещение в самый верх
		case "home", "ctrl+home":
			m.vp.GotoTop()
			return m, nil

		// Перемещение в самый низ
		case "end", "ctrl+end":
			m.vp.GotoBottom()
			return m, nil

		default:
			var cmd tea.Cmd
			m.vp, cmd = m.vp.Update(msg)
			return m, cmd
		}

	case tea.MouseMsg:
		// Передаем события мыши в viewport для скролла
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd
	}
	return m, nil
}

// getDeleteStyle возвращает стиль для удаления.
func (m model) getDangerStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(m.appConfig.ConfigManager.GetConfig().Colors.DialogDanger))
}

// getActionStyle возвращает стиль для положительного действия.
func (m model) getActionStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(m.appConfig.ConfigManager.GetConfig().Colors.DialogAction))
}

// getHintStyle возвращает стиль для подсказок.
func (m model) getHintStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(m.appConfig.ConfigManager.GetConfig().Colors.DialogHint)).Faint(true)
}

func (m *model) resize(width, height int) {
	m.width, m.height = width, height
	// Последний столбец занят индикатором прокрутки.
	m.vp.SetWidth(max(1, width-1))
	m.vp.SetHeight(max(0, height-lipgloss.Height(m.footer())))
	m.vp.SetContent(m.buildContent())
}

func (m model) View() tea.View {
	content := m.footer()
	if m.vp.Height() > 0 {
		body := m.vp.View()
		total := m.vp.TotalLineCount()
		if m.width > 1 && total > m.vp.Height() {
			body = m.addScrollIndicator(body, m.vp.YOffset(), total, m.vp.Height())
		}
		content = body + "\n" + content
	}
	view := tea.NewView(content)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	return view
}

func (m model) footer() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	var actions []string
	for i, choice := range choices {
		prefix := "  "
		if i == m.cursor {
			prefix = "» "
		}
		label := ansi.Truncate(prefix+choice, m.width, "…")
		if i == 0 {
			if m.choiceType == ActionRemove {
				label = m.getDangerStyle().Render(label)
			} else {
				label = m.getActionStyle().Render(label)
			}
		}
		if m.height < len(choices) && i == m.cursor {
			return label
		}
		actions = append(actions, label)
	}

	buttons := strings.Join(actions, "\n")
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(m.appConfig.ConfigManager.GetConfig().Colors.Accent))
	title := titleStyle.Render(ansi.Wrap(app.T_("Select an action:"), m.width, ""))
	menu := title + "\n" + buttons
	if lipgloss.Height(menu) > m.height {
		return buttons
	}
	hint := app.T_("Navigation: ↑/↓ or j/k - select, Ctrl+↑/↓ or PgUp/PgDn - scroll, Ctrl+Home/End - top/bottom, Enter - choose, Esc/q - cancel")
	footer := m.getHintStyle().Render(ansi.Wrap(hint, m.width, "")) + "\n\n" + menu
	if lipgloss.Height(footer) > m.height {
		return menu
	}
	return footer
}

// addScrollIndicator добавляет вертикальный индикатор прокрутки справа от контента.
func (m model) addScrollIndicator(contentView string, yOffset, totalLines, viewportHeight int) string {
	lines := strings.Split(contentView, "\n")
	scrollPercent := float64(yOffset) / float64(totalLines-viewportHeight)
	thumbIndex := int(scrollPercent * float64(viewportHeight))
	if thumbIndex >= viewportHeight {
		thumbIndex = viewportHeight - 1
	}

	indicatorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(m.appConfig.ConfigManager.GetConfig().Colors.DialogScroll))
	for i := range lines {
		indicator := " "
		if i == thumbIndex {
			indicator = indicatorStyle.Render("█")
		}
		lines[i] = lines[i] + indicator
	}
	return strings.Join(lines, "\n")
}

// buildEssentialWarning возвращает предупреждение о критически важных пакетах
func (m model) buildEssentialWarning() string {
	if len(m.pckChange.EssentialPackages) == 0 {
		return ""
	}

	deleteColor := lipgloss.Color(m.appConfig.ConfigManager.GetConfig().Colors.DialogDanger)
	keyStyle := lipgloss.NewStyle().Foreground(deleteColor).PaddingLeft(1)
	valueStyle := lipgloss.NewStyle()

	const keyWidth = 21

	items := make([]string, 0, len(m.pckChange.EssentialPackages))
	for _, ep := range m.pckChange.EssentialPackages {
		if ep.Reason != "" && ep.Reason != ep.Name {
			items = append(items, fmt.Sprintf("%s (%s)", ep.Name, ep.Reason))
		} else {
			items = append(items, ep.Name)
		}
	}

	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(deleteColor)

	var content strings.Builder
	content.WriteString(headerStyle.Render(app.T_("WARNING: Packages critical for system operation will be removed")))
	content.WriteString("\n\n")

	boxInnerWidth := m.vp.Width() - 2 - 2 - 2 - keyWidth - 3
	essentialStr := m.formatDependencies(items, boxInnerWidth)
	content.WriteString(formatLine(app.T_("Essential packages"), essentialStr, keyWidth, keyStyle, valueStyle))

	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(deleteColor).
		Width(m.vp.Width()-2).
		Padding(0, 1)

	return boxStyle.Render(content.String())
}

// buildContent генерирует основное содержимое, которое помещается в viewport.
// Здесь выводится информация о пакетах и изменения, без интерактивного меню.
func (m model) buildContent() string {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(m.appConfig.ConfigManager.GetConfig().Colors.Accent))
	colors := m.appConfig.ConfigManager.GetConfig().Colors
	labelColor := lipgloss.LightDark(m.darkBackground)(lipgloss.Color(colors.DialogLabelLight), lipgloss.Color(colors.DialogLabelDark))
	keyStyle := lipgloss.NewStyle().Foreground(labelColor).PaddingLeft(1)
	valueStyle := lipgloss.NewStyle()

	var sb strings.Builder
	const keyWidth = 21

	if warning := m.buildEssentialWarning(); warning != "" {
		sb.WriteString(warning)
		sb.WriteString("\n")
	}

	depAvailWidth := m.vp.Width() - keyWidth - 4

	// Сначала затронутые изменения
	sb.WriteString(titleStyle.Render(fmt.Sprintf("\n%s\n", app.T_("Affected changes:"))))
	extraStr := m.formatDependencies(m.pckChange.ExtraInstalled, depAvailWidth)
	upgradeStr := m.formatDependencies(m.pckChange.UpgradedPackages, depAvailWidth)
	installStr := m.formatDependencies(m.pckChange.NewInstalledPackages, depAvailWidth)
	removeStr := m.formatDependencies(m.pckChange.RemovedPackages, depAvailWidth)
	keptBackStr := m.formatDependencies(m.pckChange.KeptBackPackages, depAvailWidth)
	sb.WriteString("\n" + formatLine(app.T_("Extra packages"), extraStr, keyWidth, keyStyle, valueStyle))
	sb.WriteString("\n" + formatLine(app.T_("Will be updated"), upgradeStr, keyWidth, keyStyle, valueStyle))
	sb.WriteString("\n" + formatLine(app.T_("Will be installed"), installStr, keyWidth, keyStyle, valueStyle))
	sb.WriteString("\n" + formatLine(app.T_("Will be removed"), removeStr, keyWidth, keyStyle, valueStyle))
	sb.WriteString("\n" + formatLine(app.T_("Kept back"), keptBackStr, keyWidth, keyStyle, valueStyle))

	// Затем итоги
	packageUpgradedCount := fmt.Sprintf(app.TN_("%d package", "%d packages", m.pckChange.UpgradedCount), m.pckChange.UpgradedCount)
	packageNewInstalledCount := fmt.Sprintf(app.TN_("%d package", "%d packages", m.pckChange.NewInstalledCount), m.pckChange.NewInstalledCount)
	packageRemovedCount := fmt.Sprintf(app.TN_("%d package", "%d packages", m.pckChange.RemovedCount), m.pckChange.RemovedCount)
	packageKeptBackCount := fmt.Sprintf(app.TN_("%d package", "%d packages", m.pckChange.KeptBackCount), m.pckChange.KeptBackCount)
	packageNotUpgradedCount := fmt.Sprintf(app.TN_("%d package", "%d packages", m.pckChange.NotUpgradedCount), m.pckChange.NotUpgradedCount)

	sb.WriteString(titleStyle.Render(fmt.Sprintf("\n\n%s\n", app.T_("Total:"))))
	sb.WriteString("\n" + formatLine(app.T_("Will be updated"), packageUpgradedCount, keyWidth, keyStyle, valueStyle))
	sb.WriteString("\n" + formatLine(app.T_("Will be installed"), packageNewInstalledCount, keyWidth, keyStyle, valueStyle))
	sb.WriteString("\n" + formatLine(app.T_("Will be removed"), packageRemovedCount, keyWidth, keyStyle, valueStyle))
	sb.WriteString("\n" + formatLine(app.T_("Kept back"), packageKeptBackCount, keyWidth, keyStyle, valueStyle))
	sb.WriteString("\n" + formatLine(app.T_("Not upgraded"), packageNotUpgradedCount, keyWidth, keyStyle, valueStyle))
	if m.choiceType == ActionUpgrade || m.choiceType == ActionInstall || m.choiceType == ActionDownload {
		sb.WriteString("\n" + formatLine(app.T_("Downloaded Size"), helper.AutoSize(int(m.pckChange.DownloadSize)), keyWidth, keyStyle, valueStyle))
		sb.WriteString("\n" + formatLine(app.T_("Installed Size"), helper.AutoSize(int(m.pckChange.InstallSize)), keyWidth, keyStyle, valueStyle))
	}

	// В конце - информация о пакетах
	if m.choiceType != ActionUpgrade && len(m.pkg) > 0 {
		infoPackage := fmt.Sprintf("\n\n%s\n", app.TN_("Package information:", "Packages information:", len(m.pkg)))
		sb.WriteString(titleStyle.Render(infoPackage))
	}

	// Для больших списков показываем только названия пакетов
	if len(m.pkg) > 200 {
		for i, pkg := range m.pkg {
			if i == 0 && len(m.pkg) > 1 {
				sb.WriteString(titleStyle.Render(fmt.Sprintf("\n%s\n", app.T_("Package list:"))))
			}

			statusText := m.statusPackage(pkg)
			installedText := ""
			if pkg.Installed {
				installedText = " " + m.getActionStyle().Render(app.T_("[Installed]"))
			}

			line := fmt.Sprintf("• %s%s - %s", pkg.Name, installedText, statusText)
			sb.WriteString("\n" + valueStyle.Render(line))
		}
	} else {
		// Обычный детальный вывод для списков ≤200 пакетов
		for i, pkg := range m.pkg {
			if len(m.pkg) > 1 {
				sb.WriteString(titleStyle.Render("\n"))
				sb.WriteString(titleStyle.Render(fmt.Sprintf(app.T_("\nPackage %d:"), i+1)))
			}
			installedText := m.getHintStyle().Render(app.T_("No"))
			if pkg.Installed {
				installedText = m.getActionStyle().Render(app.T_("Yes"))
			}

			sb.WriteString("\n" + formatLine(app.T_("Name"), pkg.Name, keyWidth, keyStyle, valueStyle))
			sb.WriteString("\n" + formatLine(app.T_("Action"), m.statusPackage(pkg), keyWidth, keyStyle, valueStyle))
			sb.WriteString("\n" + formatLine(app.T_("Category"), pkg.Section, keyWidth, keyStyle, valueStyle))
			sb.WriteString("\n" + formatLine(app.T_("Maintainer"), pkg.Maintainer, keyWidth, keyStyle, valueStyle))
			sb.WriteString("\n" + formatLine(app.T_("Installed"), installedText, keyWidth, keyStyle, valueStyle))

			if pkg.Installed {
				// Выводим "Версия в облаке" обычным стилем
				sb.WriteString("\n" + formatLine(app.T_("Repository version"), pkg.Version, keyWidth, keyStyle, valueStyle))
				// Сравниваем версию в системе и облаке
				var systemVersionColored string
				if pkg.VersionInstalled == pkg.Version {
					systemVersionColored = m.getActionStyle().Render(pkg.VersionInstalled)
				} else {
					systemVersionColored = m.getDangerStyle().Render(pkg.VersionInstalled)
				}
				// Выводим "Версия в системе", уже с раскрашенным текстом
				sb.WriteString("\n" + formatLine(app.T_("System version"), systemVersionColored, keyWidth, keyStyle, valueStyle))
			} else {
				sb.WriteString("\n" + formatLine(app.T_("Repository version"), pkg.Version, keyWidth, keyStyle, valueStyle))
			}
			sb.WriteString("\n" + formatLine(app.T_("Size"), helper.AutoSize(pkg.InstalledSize), keyWidth, keyStyle, valueStyle))

			dependsStr := m.formatDependencies(pkg.Depends, depAvailWidth)
			sb.WriteString("\n" + formatLine(app.T_("Dependencies"), dependsStr, keyWidth, keyStyle, valueStyle))
		}
	}

	return sb.String()
}

func (m model) statusPackage(pkg _package.Package) string {
	// Создаём список возможных имён пакета для поиска в изменениях
	possibleNames := []string{pkg.Name}

	// Если архитектура i586, добавляем дополнительные варианты имён
	if pkg.Architecture == "i586" {
		possibleNames = append(possibleNames,
			"i586-"+pkg.Name,
			"i586-"+pkg.Name+".32bit",
		)
	}

	// Добавляем aliases если они есть
	possibleNames = append(possibleNames, pkg.Aliases...)

	// Проверяем все возможные имена во всех списках изменений
	for _, name := range possibleNames {
		if slices.Contains(m.pckChange.ExtraInstalled, name) || slices.Contains(m.pckChange.NewInstalledPackages, name) {
			if m.choiceType == ActionDownload {
				return m.getActionStyle().Render(app.T_("Will be downloaded"))
			}
			return m.getActionStyle().Render(app.T_("Will be installed"))
		}

		if slices.Contains(m.pckChange.UpgradedPackages, name) {
			if m.choiceType == ActionDownload {
				return m.getActionStyle().Render(app.T_("Will be downloaded"))
			}
			return m.getActionStyle().Render(app.T_("Will be updated"))
		}

		if slices.Contains(m.pckChange.RemovedPackages, name) {
			return m.getDangerStyle().Render(app.T_("Will be removed"))
		}
	}

	return m.getHintStyle().Render(app.T_("No"))
}

func (m model) formatDependencies(depends []string, availableWidth int) string {
	var filtered []string
	for _, dep := range depends {
		if strings.Contains(dep, "/") || strings.Contains(dep, ".so") {
			continue
		}
		filtered = append(filtered, dep)
	}
	if len(filtered) == 0 {
		return app.T_("No")
	}
	if len(filtered) > 500 {
		filtered = append(filtered[:500], app.T_("and others"))
	}
	maxLen := 0
	for _, dep := range filtered {
		if len(dep) > maxLen {
			maxLen = len(dep)
		}
	}
	colWidth := maxLen + 2
	if availableWidth < colWidth {
		availableWidth = colWidth
	}
	cols := availableWidth / colWidth
	if cols < 1 {
		cols = 1
	}
	var sb strings.Builder
	for i, dep := range filtered {
		sb.WriteString(fmt.Sprintf("%-*s", colWidth, dep))
		if (i+1)%cols == 0 || i == len(filtered)-1 {
			sb.WriteString("\n")
		}
	}

	// Убираем последний перевод строки
	resultStr := sb.String()
	resultStr = strings.TrimSuffix(resultStr, "\n")

	return resultStr
}

func formatLine(key, value string, keyWidth int, keyStyle, valueStyle lipgloss.Style) string {
	keyLen := lipgloss.Width(key)
	padding := ""
	if keyLen < keyWidth {
		padding = strings.Repeat(" ", keyWidth-keyLen)
	}
	formattedKey := keyStyle.Render(key + padding)
	lines := strings.Split(value, "\n")
	result := formattedKey + valueStyle.Render(": "+lines[0])
	indent := strings.Repeat(" ", keyWidth+3)
	for _, line := range lines[1:] {
		result += "\n" + indent + valueStyle.Render(line)
	}
	return result
}
