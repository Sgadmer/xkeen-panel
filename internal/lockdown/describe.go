package lockdown

import (
	"fmt"
	"strings"
)

// Describe renders the inventory and plan for a person. MAC addresses are
// shortened: the report may end up in a chat or an issue.
func Describe(inv Inventory, p Plan) string {
	var b strings.Builder
	line := func(format string, a ...interface{}) { fmt.Fprintf(&b, format+"\n", a...) }
	line("Закрытая политика %s — разведка (ничего не меняется)", Description)
	if inv.XKeen != nil {
		line("Политика XKeen: %s (метка 0x%s, таблица %s)", inv.XKeen.Name, strings.TrimPrefix(inv.XKeen.Mark, "0x"), inv.XKeen.Table4)
	} else {
		line("Политика XKeen: нет")
	}
	if inv.Locked != nil {
		line("Закрытая политика: %s (метка 0x%s, таблица %s)", inv.Locked.Name, strings.TrimPrefix(inv.Locked.Mark, "0x"), inv.Locked.Table4)
	} else {
		line("Закрытая политика: ещё нет")
	}
	if len(inv.UserPolicies) > 0 {
		line("Пользовательские политики в xkeen.json: %s", strings.Join(inv.UserPolicies, ", "))
	}
	line("")
	if len(p.Blockers) > 0 {
		line("Установка невозможна:")
		for _, s := range p.Blockers {
			line("  - %s", s)
		}
		return b.String()
	}
	if p.Done() {
		line("Всё уже на месте. Проверка: -lockdown verify")
		return b.String()
	}
	line("План:")
	if p.CreateLocked {
		line("  1. Создать пустую политику %s без выходов и проверить, что прошивка её блокирует (IPv4 и IPv6). Не прошла — удалить и остановиться.", Description)
	}
	if p.AddUserPolicy {
		line("  2. Добавить %s в xkeen.json как пользовательскую политику XKeen (все порты).", Description)
	}
	line("  3. Поставить хук: ping и локальные адреса устройств закрытой политики идут как раньше.")
	if len(p.MoveHosts) > 0 || len(p.MoveSegments) > 0 {
		line("  4. Перенести в закрытую политику:")
		for _, h := range p.MoveHosts {
			line("       устройство %s (сейчас %s)", label(h), h.Policy)
		}
		for _, s := range p.MoveSegments {
			line("       новые устройства сегмента %s (сейчас %s)", s.Interface, s.Policy)
		}
	}
	line("  5. Перезапустить XKeen (-lockdown-restart), чтобы он перехватывал закрытую политику. До этого её устройства без интернета — без утечки.")
	if len(p.Foreign) > 0 {
		line("")
		line("Не трогаются (свои политики пользователя):")
		for _, h := range p.Foreign {
			line("  - %s в %s", label(h), h.Policy)
		}
	}
	line("")
	line("Устройства без политики («Напрямую») не меняются.")
	return b.String()
}
