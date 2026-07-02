package concurrency

import (
	"sync"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/panjf2000/ants/v2"
)

// WorkerPool 协程工作池
type WorkerPool interface {
	Submit(func()) error
}

var (
	once              = sync.Once{}
	defaultWorkerPool *GoWorkerPool
)

// GoWorkerPool golang 协程工作池
type GoWorkerPool struct {
	pool *ants.Pool
}

// Submit 提交任务
func (g *GoWorkerPool) Submit(f func()) error {
	return g.pool.Submit(f)
}

// Release 释放协程池资源
func (g *GoWorkerPool) Release() {
	if g.pool == nil {
		return
	}
	g.pool.Release()
}

// GetDefaultWorkerPool 获取默认的协程工作池（20 worker，空闲 5 秒回收）
func GetDefaultWorkerPool() *GoWorkerPool {
	once.Do(func() {
		pool, err := ants.NewPool(
			20,
			ants.WithExpiryDuration(5*time.Second),
		)
		if err != nil {
			log.Errorf("init worker pool failed: %v", err)
		}
		defaultWorkerPool = &GoWorkerPool{pool: pool}
	})
	return defaultWorkerPool
}
