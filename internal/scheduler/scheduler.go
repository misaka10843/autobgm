package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/misaka10843/autobgm/internal/config"
)

type TaskStatus struct {
	LastRun *time.Time `json:"last_run"`
	Status  string     `json:"status"`
	Error   string     `json:"error"`
	Running bool       `json:"running"`
}

type StatusSnapshot struct {
	RSS    TaskStatus `json:"rss"`
	Rename TaskStatus `json:"rename"`
}

type Scheduler struct {
	store    *config.Store
	rssFn    func(context.Context) error
	renameFn func(context.Context) error

	mu           sync.Mutex
	c            *cron.Cron
	rssStatus    TaskStatus
	renameStatus TaskStatus
	ctx          context.Context
	cancel       context.CancelFunc
}

func New(store *config.Store, rssFn, renameFn func(context.Context) error) *Scheduler {
	return &Scheduler{
		store:        store,
		rssFn:        rssFn,
		renameFn:     renameFn,
		rssStatus:    TaskStatus{Status: "idle"},
		renameStatus: TaskStatus{Status: "idle"},
	}
}

func (s *Scheduler) Start(parent context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ctx, s.cancel = context.WithCancel(parent)
	return s.rebuildLocked()
}

func (s *Scheduler) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c != nil {
		s.c.Stop()
	}
	return s.rebuildLocked()
}

func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
	if s.c != nil {
		<-s.c.Stop().Done()
		s.c = nil
	}
}

func (s *Scheduler) rebuildLocked() error {
	cfg := s.store.Get().Scheduler
	c := cron.New(cron.WithChain(cron.SkipIfStillRunning(cron.DiscardLogger)))

	if cfg.RSSCron != "" {
		if _, err := c.AddFunc(cfg.RSSCron, func() { _ = s.RunRSS(s.ctx) }); err != nil {
			return fmt.Errorf("invalid rss_cron %q: %w", cfg.RSSCron, err)
		}
	}
	if cfg.RenameCron != "" {
		if _, err := c.AddFunc(cfg.RenameCron, func() { _ = s.RunRename(s.ctx) }); err != nil {
			return fmt.Errorf("invalid rename_cron %q: %w", cfg.RenameCron, err)
		}
	}
	c.Start()
	s.c = c
	return nil
}

func (s *Scheduler) RunRSS(ctx context.Context) error {
	return s.runTask(ctx, &s.rssStatus, s.rssFn)
}

func (s *Scheduler) RunRename(ctx context.Context) error {
	return s.runTask(ctx, &s.renameStatus, s.renameFn)
}

func (s *Scheduler) Status() StatusSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return StatusSnapshot{
		RSS:    s.rssStatus,
		Rename: s.renameStatus,
	}
}

func (s *Scheduler) runTask(ctx context.Context, st *TaskStatus, fn func(context.Context) error) error {
	s.mu.Lock()
	if st.Running {
		s.mu.Unlock()
		return nil
	}
	st.Running = true
	st.Status = "running"
	s.mu.Unlock()

	err := fn(ctx)
	now := time.Now().UTC()

	s.mu.Lock()
	st.Running = false
	st.LastRun = &now
	if err != nil {
		st.Status = "error"
		st.Error = err.Error()
	} else {
		st.Status = "ok"
		st.Error = ""
	}
	s.mu.Unlock()
	return err
}
