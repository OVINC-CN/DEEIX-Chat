package conversation

import (
	"context"
	"time"

	appusersettings "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/usersettings"
	"go.uber.org/zap"
)

const (
	// userSettingCacheTTL：用户设置在会话期间几乎不变，缓存 10 分钟。
	userSettingCacheTTL = 10 * time.Minute
)

// getUserSettingCached 从共享缓存读取用户设置，未命中或缓存不可用时回退到 DB。
func (s *Service) getUserSettingCached(ctx context.Context, userID uint, key string) (string, error) {
	if value, fixed := appusersettings.FixedValue(key); fixed {
		return value, nil
	}
	if s.cache == nil {
		return s.repo.GetUserSettingValue(ctx, userID, key)
	}
	version, versionErr := s.cache.GetUserSettingCacheVersion(ctx, userID, key, userSettingCacheTTL)
	if versionErr == nil {
		if value, ok, err := s.cache.GetUserSettingCache(ctx, userID, key, version); err == nil && ok {
			return value, nil
		} else if err != nil && s.logger != nil {
			s.logger.Warn("user_setting_cache_read_failed", zap.Uint("user_id", userID), zap.String("key", key), zap.Error(err))
		}
	} else if s.logger != nil {
		s.logger.Warn("user_setting_cache_version_read_failed", zap.Uint("user_id", userID), zap.String("key", key), zap.Error(versionErr))
	}
	value, err := s.repo.GetUserSettingValue(ctx, userID, key)
	if err != nil {
		return "", err
	}
	if versionErr == nil {
		if err := s.cache.SetUserSettingCache(ctx, userID, key, version, value, userSettingCacheTTL); err != nil && s.logger != nil {
			s.logger.Warn("user_setting_cache_write_failed", zap.Uint("user_id", userID), zap.String("key", key), zap.Error(err))
		}
	}
	return value, nil
}

// RefreshUserSettingCache 推进指定设置的共享缓存版本，并用数据库中已提交的当前值回填新版本。
// 版本化数据键保证了在途旧读取与并发更新都无法覆盖当前值。
func (s *Service) RefreshUserSettingCache(ctx context.Context, userID uint, keys []string) {
	if s.cache == nil {
		return
	}
	versions := make(map[string]string, len(keys))
	refreshKeys := make([]string, 0, len(keys))
	for _, key := range keys {
		version, err := s.cache.AdvanceUserSettingCacheVersion(ctx, userID, key, userSettingCacheTTL)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("user_setting_cache_version_advance_failed", zap.Uint("user_id", userID), zap.String("key", key), zap.Error(err))
			}
			continue
		}
		versions[key] = version
		refreshKeys = append(refreshKeys, key)
	}
	values, err := s.repo.GetUserSettingValues(ctx, userID, refreshKeys)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("user_setting_cache_refresh_load_failed", zap.Uint("user_id", userID), zap.Error(err))
		}
		return
	}
	for _, key := range refreshKeys {
		if err := s.cache.SetUserSettingCache(ctx, userID, key, versions[key], values[key], userSettingCacheTTL); err != nil && s.logger != nil {
			s.logger.Warn("user_setting_cache_refresh_write_failed", zap.Uint("user_id", userID), zap.String("key", key), zap.Error(err))
		}
	}
}
