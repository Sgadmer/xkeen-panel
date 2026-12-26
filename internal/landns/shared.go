package landns

import (
	"context"
	"sync"
	"time"
)

// Questions for the router's own DNS are shared: while one is being answered,
// the same question of another program waits for that answer without a seat of
// its own. Otherwise a single name the router does not answer, asked again and
// again by an application, takes every seat and refuses healthy sites. Only
// Local questions: their transport is always the same, so no reply can cross
// from one exit to another.
type shared struct {
	mu      sync.Mutex
	flights map[string]*flight
	joined  int
}

type flight struct {
	done  chan struct{}
	reply []byte
	issue Issue
}

// maxJoined bounds the questions waiting for somebody else's answer.
const maxJoined = 256

func flightKey(route Route, wire []byte) string {
	if route.Kind != Local || route.Resolve == nil || len(wire) < 2 {
		return ""
	}
	return route.Key + "\x00" + string(wire[2:]) // without the id
}

// join returns the flight to wait for, or starts one for a question that has
// a seat. Neither means the question goes on as an ordinary one.
func (s *shared) join(key string, seated bool) (other, own *flight) {
	if key == "" {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if f := s.flights[key]; f != nil {
		if s.joined >= maxJoined {
			return nil, nil
		}
		s.joined++
		return f, nil
	}
	if !seated {
		return nil, nil
	}
	if s.flights == nil {
		s.flights = map[string]*flight{}
	}
	f := &flight{done: make(chan struct{})}
	s.flights[key] = f
	return nil, f
}

func (s *shared) land(key string, f *flight, reply []byte, issue Issue) {
	s.mu.Lock()
	delete(s.flights, key)
	s.mu.Unlock()
	f.reply, f.issue = reply, issue
	close(f.done)
}

// follow answers a question with the result of another one.
func (s *Server) follow(f *flight, q question, route Route, packet []byte, udp bool, start time.Time) []byte {
	ctx, cancel := context.WithTimeout(s.ctx, resolveTimeout)
	defer cancel()
	defer func() { s.shared.mu.Lock(); s.shared.joined--; s.shared.mu.Unlock() }()
	issue, reply := Timeout, []byte(nil)
	select {
	case <-f.done:
		issue, reply = f.issue, f.reply
	case <-ctx.Done():
		if s.ctx.Err() != nil {
			return q.failure(packet)
		}
	}
	s.finish(q, route, issue, time.Since(start))
	if reply == nil {
		return q.failure(packet)
	}
	if udp && len(reply) > q.udpSize {
		return q.truncated(packet, reply)
	}
	mine := append([]byte(nil), reply...)
	copy(mine[:2], packet[:2])
	return mine
}
