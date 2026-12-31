package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"

	"adv/pkg/queue"
	"adv/pkg/scheduler"
)

type SchedulerConfig struct {
	Enabled  bool        `yaml:"enabled"`
	Timezone string      `yaml:"timezone"`
	Jobs     []JobConfig `yaml:"jobs"`
}

type JobConfig struct {
	Name    string         `yaml:"name"`
	Cron    string         `yaml:"cron"`
	Type    string         `yaml:"type"`
	Queue   string         `yaml:"queue"`
	Payload map[string]any `yaml:"payload"`
}

func defaultScheduler() SchedulerConfig {
	return SchedulerConfig{
		Timezone: "Asia/Shanghai",
		Jobs:     []JobConfig{{Name: "heartbeat", Cron: "*/10 * * * * *", Type: "log"}},
	}
}

func (c *SchedulerConfig) applyEnv(getenv func(string) string) error {
	overrideEnv(&c.Timezone, getenv("ADV_SCHEDULER_TIMEZONE"))
	if v := getenv("ADV_SCHEDULER_ENABLED"); v != "" {
		enabled, err := strconv.ParseBool(v)
		if err != nil {
			return errors.New("ADV_SCHEDULER_ENABLED 必须是布尔值")
		}
		c.Enabled = enabled
	}
	if v := getenv("ADV_SCHEDULER_JOBS"); v != "" {
		var jobs []JobConfig
		if err := yaml.UnmarshalWithOptions([]byte(v), &jobs, yaml.Strict()); err != nil {
			return errors.New("ADV_SCHEDULER_JOBS 必须是有效的任务列表")
		}
		c.Jobs = jobs
	}
	return nil
}

type ScheduledTask struct {
	JobConfig
	Schedule scheduler.Schedule
}

// Tasks 在启动任何任务前校验完整列表，避免部分任务已运行后才发现配置错误。
func (c SchedulerConfig) Tasks(rabbitEnabled bool) ([]ScheduledTask, error) {
	if !c.Enabled {
		return nil, nil
	}
	if len(c.Jobs) == 0 {
		return nil, errors.New("启用定时任务时 scheduler.jobs 不能为空")
	}
	tasks := make([]ScheduledTask, 0, len(c.Jobs))
	names := make(map[string]bool)
	for i, job := range c.Jobs {
		job.Name = strings.TrimSpace(job.Name)
		if job.Name == "" || names[job.Name] {
			return nil, fmt.Errorf("scheduler.jobs[%d].name 不能为空或重复", i)
		}
		names[job.Name] = true
		plan, err := scheduler.Parse(job.Cron, c.Timezone)
		if err != nil {
			return nil, fmt.Errorf("scheduler.jobs[%d] 的 cron 或时区无效: %w", i, err)
		}
		switch job.Type {
		case "log":
			if job.Queue != "" || job.Payload != nil {
				return nil, fmt.Errorf("scheduler.jobs[%d] 日志任务不支持 queue 或 payload", i)
			}
		case "publish":
			if !rabbitEnabled {
				return nil, fmt.Errorf("scheduler.jobs[%d] 投递任务需要启用 RabbitMQ", i)
			}
			if err := queue.ValidateName(job.Queue); err != nil {
				return nil, fmt.Errorf("scheduler.jobs[%d].queue 无效: %w", i, err)
			}
			if _, err := json.Marshal(job.Payload); err != nil || job.Payload == nil {
				return nil, fmt.Errorf("scheduler.jobs[%d].payload 必须是 JSON 对象", i)
			}
		default:
			return nil, fmt.Errorf("scheduler.jobs[%d].type 必须为 log 或 publish", i)
		}
		tasks = append(tasks, ScheduledTask{JobConfig: job, Schedule: plan})
	}
	return tasks, nil
}
