package cache

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"waybill-renderer/pkg/common"
)

type CacheManager struct {
	client *redis.Client
	ttl    time.Duration
	enabled bool
}

type CacheEntry struct {
	Content     []byte    `json:"content"`
	ContentType string    `json:"content_type"`
	CreatedAt   time.Time `json:"created_at"`
	OrderNo     string    `json:"order_no"`
	Format      string    `json:"format"`
	Carrier     string    `json:"carrier"`
}

func NewCacheManager(addr, password string, db int, ttlSeconds int, enabled bool) *CacheManager {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})

	return &CacheManager{
		client:  client,
		ttl:     time.Duration(ttlSeconds) * time.Second,
		enabled: enabled,
	}
}

func (cm *CacheManager) Ping() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return cm.client.Ping(ctx).Err()
}

func (cm *CacheManager) generateKey(orderNo, format, carrier string) string {
	data := fmt.Sprintf("%s:%s:%s", orderNo, format, carrier)
	hash := md5.Sum([]byte(data))
	return "waybill:" + hex.EncodeToString(hash[:])
}

func (cm *CacheManager) Get(orderNo, format, carrier string) (*CacheEntry, bool, error) {
	if !cm.enabled {
		return nil, false, nil
	}

	key := cm.generateKey(orderNo, format, carrier)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	data, err := cm.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}

	var entry CacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, false, err
	}

	common.InfoLogger.Printf("Cache hit for order: %s, format: %s", orderNo, format)
	return &entry, true, nil
}

func (cm *CacheManager) Set(orderNo, format, carrier string, content []byte, contentType string) error {
	if !cm.enabled {
		return nil
	}

	key := cm.generateKey(orderNo, format, carrier)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	entry := CacheEntry{
		Content:     content,
		ContentType: contentType,
		CreatedAt:   time.Now(),
		OrderNo:     orderNo,
		Format:      format,
		Carrier:     carrier,
	}

	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}

	if err := cm.client.Set(ctx, key, data, cm.ttl).Err(); err != nil {
		return err
	}

	common.InfoLogger.Printf("Cached waybill for order: %s, format: %s", orderNo, format)
	return nil
}

func (cm *CacheManager) Delete(orderNo, format, carrier string) error {
	if !cm.enabled {
		return nil
	}

	key := cm.generateKey(orderNo, format, carrier)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return cm.client.Del(ctx, key).Err()
}

func (cm *CacheManager) ClearByOrder(orderNo string) error {
	if !cm.enabled {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pattern := "waybill:*"
	iter := cm.client.Scan(ctx, 0, pattern, 0).Iterator()

	for iter.Next(ctx) {
		key := iter.Val()
		data, err := cm.client.Get(ctx, key).Bytes()
		if err != nil {
			continue
		}

		var entry CacheEntry
		if err := json.Unmarshal(data, &entry); err != nil {
			continue
		}

		if entry.OrderNo == orderNo {
			cm.client.Del(ctx, key)
		}
	}

	return iter.Err()
}

func (cm *CacheManager) GetStats() (map[string]interface{}, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pattern := "waybill:*"
	var count int64
	iter := cm.client.Scan(ctx, 0, pattern, 0).Iterator()

	for iter.Next(ctx) {
		count++
	}

	if err := iter.Err(); err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"total_cached": count,
		"ttl_seconds":  cm.ttl.Seconds(),
		"enabled":      cm.enabled,
	}, nil
}

func (cm *CacheManager) Close() error {
	return cm.client.Close()
}
