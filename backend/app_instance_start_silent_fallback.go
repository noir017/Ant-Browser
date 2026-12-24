package backend

import (
	"errors"
	"fmt"
	"strings"

	"ant-chrome/backend/internal/logger"
)

// errSilentLaunchUnsupported 表示当前内核没有静默启动依赖的 CDP Extensions 接口（例如 Cloak 146）。
var errSilentLaunchUnsupported = errors.New("当前内核不支持静默启动")

// classifySilentExtensionError 把「内核没有这个 CDP 方法」和其他失败区分开，前者可以回退到普通启动。
func classifySilentExtensionError(err error) error {
	if err == nil {
		return nil
	}
	text := err.Error()
	if strings.Contains(text, "wasn't found") || strings.Contains(text, "Method not available") {
		return fmt.Errorf("%w: %w", errSilentLaunchUnsupported, err)
	}
	return err
}

// startSilentOrVisible 先尝试静默启动；仅当内核不支持时改用普通启动，其他错误原样返回。
func startSilentOrVisible(profileID string, silent, visible func() (*BrowserProfile, error)) (*BrowserProfile, error) {
	profile, err := silent()
	if !errors.Is(err, errSilentLaunchUnsupported) {
		return profile, err
	}
	logger.New("Browser").Warn("当前内核不支持静默启动，改用普通方式启动",
		logger.F("profile_id", profileID),
		logger.F("reason", err.Error()),
	)
	return visible()
}
