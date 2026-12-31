package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"adv/internal/config"
	"adv/internal/logging"
)

type taskRunner struct {
	env     string
	redis   *redis.Client
	publish func(context.Context, string, any) error
}

func (s *Services) startScheduler(parent context.Context, tasks []config.ScheduledTask, env string, shutdownTimeout time.Duration) {
	if len(tasks) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	runner := taskRunner{env: env, redis: s.redis, publish: s.queue.Publish}
	var workers sync.WaitGroup
	s.onClose("关闭定时任务异常", func() error {
		cancel()
		done := make(chan struct{})
		go func() {
			workers.Wait()
			close(done)
		}()
		select {
		case <-done:
			return nil
		case <-time.After(shutdownTimeout):
			return errors.New("等待定时任务退出超时")
		}
	})
	for _, task := range tasks {
		workers.Go(func() {
			task.Schedule.Run(ctx, func(ctx context.Context, at time.Time) {
				runner.run(ctx, task.JobConfig, at)
			})
		})
	}
	slog.Info("定时任务已启动", "count", len(tasks), "redis", s.redis != nil)
}

func (r taskRunner) run(parent context.Context, job config.JobConfig, at time.Time) {
	logger := slog.With("job", job.Name, "type", job.Type, "scheduled_at", at)
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	err := logging.RunWithRecovery(logger, "定时任务异常", func() error {
		if r.redis != nil {
			// 发布期间新旧实例可能并存。按计划时间占位，完成后保留键，避免较晚唤醒的实例再次投递。
			key := fmt.Sprintf("adv:%s:scheduler:%s:%d", r.env, job.Name, at.Unix())
			claimed, err := r.redis.SetNX(ctx, key, "1", time.Hour).Result()
			if err != nil {
				return fmt.Errorf("获取定时任务执行权失败: %w", err)
			}
			if !claimed {
				return nil
			}
		}
		if job.Type == "publish" {
			if err := r.publish(ctx, job.Queue, job.Payload); err != nil {
				return err
			}
		}
		logger.Info("定时任务执行完成")
		return nil
	})
	if err != nil && parent.Err() == nil {
		logger.Error("定时任务执行失败", "error", err)
	}
}
