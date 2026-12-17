package cardcontroller

import (
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"strings"
	"sync/atomic"
	"time"
)

// Only a capacity check is retained. Never replay a stale candidate profile,
// catalogue or user choice when a long-running connection ends.
type poolUpdates struct {
	wait atomic.Pointer[deferredSwap]
}

// SetPanelLogger is called once before the background workers start.
func (c *Controller) SetPanelLogger(write func(string, ...any)) { c.panelLogger = write }

func (c *Controller) PoolUpdatePending() bool { return c.updates.wait.Load() != nil }

func (c *Controller) panelLog(format string, args ...any) {
	if c.panelLogger != nil {
		c.panelLogger("[MIHOMO] "+format, args...)
	}
}

// These errors can come from a file, a provider or an HTTP endpoint. Only
// stable, local reasons may reach the panel journal, never arbitrary values.
func poolUpdateReason(err error) string {
	var status apiResponseError
	var wait *deferredSwap
	switch {
	case errors.As(err, &wait):
		return wait.Error()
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
		"не удалось проверить открытые соединения пулов при запуске панели",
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
	switch {
	case strings.HasPrefix(err.Error(), "ядро пула не сообщило о сервере"):
		return "в ответе ядра пула нет выбранного сервера"
	case strings.HasPrefix(err.Error(), "не удалось выбрать сервер пула"):
		return "ядро Xray не подтвердило смену сервера"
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

// Called under c.mu. Repeated observations of the same wait are one event.
func (c *Controller) finishPoolUpdate(err error) error {
	var wait *deferredSwap
	if errors.As(err, &wait) {
		if c.updates.wait.Swap(wait) == nil {
			c.panelLog("Обновление пула отложено. Достигнут лимит старых маршрутов (%d), ждём завершения активных соединений", maxRetired)
		}
		return nil
	}
	pending := c.updates.wait.Swap(nil) != nil
	if err != nil {
		c.panelLog("Не удалось обновить пул. Причина — %s", poolUpdateReason(err))
	} else if pending {
		c.panelLog("Отложенная проверка состава пула завершена. Маршруты актуальны")
	}
	return err
}

func (c *Controller) refreshPools(ctx context.Context) error {
	if wait := c.updates.wait.Load(); wait != nil && len(c.pending) == 0 {
		p, err := c.read()
		if err != nil {
			return c.finishPoolUpdate(err)
		}
		if wait.profile == sha256.Sum256(p.raw) && p.switching == nil {
			chains, known := c.openChains(ctx, p.api)
			if !known {
				c.panelLog("Проверка отложенного обновления пула. Mihomo не вернул список активных соединений")
				return nil
			}
			if !wait.fits(c.retired, chains, true, time.Now()) {
				return nil
			}
		}
	}
	c.soft = true
	defer func() { c.soft = false }()
	return c.finishPoolUpdate(c.reconcile(ctx, nil))
}

// RetryPoolUpdate runs under the same watchdog lock as ping saves. A failed
// read must never be treated as evidence that the old sockets have closed.
func (c *Controller) RetryPoolUpdate(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.PoolUpdatePending() || ctx.Err() != nil {
		return nil
	}
	return c.refreshPools(ctx)
}
