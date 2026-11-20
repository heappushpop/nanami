package main

import (
	"golang.org/x/time/rate"
	"sync"
	"time"
)

type visitor struct {
	lastSeen time.Time
	limiter  *rate.Limiter
}

type limiter struct {
	mutex    sync.Mutex
	visitors map[string]*visitor
}

func newLimiter() *limiter {
	limiter := &limiter{
		visitors: map[string]*visitor{},
	}

	go limiter.clean()

	return limiter
}

func (limiter *limiter) clean() {
	tick := time.Tick(time.Minute)

	for range tick {
		limiter.mutex.Lock()

		for ip, visitor := range limiter.visitors {
			if time.Since(visitor.lastSeen) > time.Minute {
				delete(limiter.visitors, ip)
			}
		}

		limiter.mutex.Unlock()
	}
}

func (limiter *limiter) get(ip string) *visitor {
	limiter.mutex.Lock()

	defer limiter.mutex.Unlock()

	v, ok := limiter.visitors[ip]

	if !ok {
		limiter.visitors[ip] = &visitor{
			lastSeen: time.Now(),
			limiter:  rate.NewLimiter(1, 3),
		}

		return limiter.visitors[ip]
	}

	v.lastSeen = time.Now()

	return v
}
