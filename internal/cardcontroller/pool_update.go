package cardcontroller

import (
	"context"
	"errors"
	"io/fs"
)

// SetPanelLogger is called once before the background workers start.
func (c *Controller) SetPanelLogger(write func(string, ...any)) { c.panelLogger = write }

func (c *Controller) panelLog(format string, args ...any) {
	if c.panelLogger != nil {
		c.panelLogger("[MIHOMO] "+format, args...)
	}
}

// These errors can come from a file, a provider or an HTTP endpoint. Only
// stable, local reasons may reach the panel journal, never arbitrary values.
func poolUpdateReason(err error) string {
	var status apiResponseError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "истекло время ожидания ответа"
	case errors.Is(err, context.Canceled):
		return "операция отменена"
	case errors.Is(err, fs.ErrPermission):
		return "нет доступа к файлам конфигурации"
	case errors.Is(err, fs.ErrNotExist):
		return "отсутствует файл конфигурации"
	case errors.As(err, &status):
		return status.Error()
	}
	switch err.Error() {
	case "не удалось запустить выбранный защищённый маршрут", "сервер исчез из подписки",
		"в выбранном пуле нет доступных серверов", "не удалось сохранить другой действующий маршрут",
		"локальный контроллер не подтверждает режим правил", "локальный API Mihomo недоступен",
		"контроллер не вернул маршруты", "повреждён лимит пула «Все локации»",
		"неподдерживаемое правило Mihomo", "неполное правило Mihomo", "конфликт существующих правил карточек",
		"исходные правила Mihomo отсутствуют", "неподдерживаемая группа или узел Mihomo", "конфликт имён карточек",
		"нужен защищённый паролем локальный контроллер Mihomo", "Mihomo должен работать в режиме правил",
		"конфигурация изменилась параллельно", "конфигурация изменена параллельно",
		"не удалось сериализовать правила", "не удалось прочитать YAML Mihomo",
		"обычный файл конфигурации Mihomo недоступен", "Mihomo отклонил конфигурацию карточек",
		"исходное состояние Mihomo не восстановлено", "исходные выборы Mihomo не подтверждены",
		"не удалось сохранить исходную конфигурацию Mihomo", "повреждены назначения карточек",
		"в защищённом режиме отсутствует общий VPN-маршрут", "не удалось изменить фильтр адресов Anthropic",
		"панель проверяет блокировку маршрутов перед сменой прокси", "версия установленного фильтра Anthropic не распознана":
		return err.Error()
	case "проверка маршрутов не прошла; восстановлен прежний профиль":
		return "проверка маршрутов не прошла, восстановлен прежний профиль"
	}
	var path *fs.PathError
	if errors.As(err, &path) {
		return "ошибка чтения или записи конфигурации"
	}
	if errors.Is(err, errPoolGroup) {
		return errPoolGroup.Error() // never the wrapping text
	}
	var step *poolStepError
	if errors.As(err, &step) {
		return step.reason
	}
	return "не удалось проверить настройки маршрутов"
}

// Keep the original error for callers, but bound the public log to a known
// operation when the underlying error contains provider or machine data.
type poolStepError struct {
	error
	reason string
}

func (e *poolStepError) Unwrap() error { return e.error }

// Called under c.mu: journals a failed automatic pool update.
func (c *Controller) finishPoolUpdate(err error) error {
	if err != nil {
		c.panelLog("Не удалось обновить пул. Причина — %s", poolUpdateReason(err))
	}
	return err
}

// refreshPools re-renders the routes from the current catalogue. Open
// connections are never waited for: the core keeps each of them on the
// server it started on, whatever the new profile contains.
func (c *Controller) refreshPools(ctx context.Context) error {
	c.soft = true
	defer func() { c.soft = false }()
	return c.finishPoolUpdate(c.reconcile(ctx, nil))
}
