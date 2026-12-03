package protection

import "sync"

type StoredOutcome struct {
	StatusCode int
	Body       []byte
	Completed  bool
}

type IdempotencyStore struct {
	mu    sync.Mutex
	items map[string]*StoredOutcome
}

func NewIdempotencyStore() *IdempotencyStore {
	return &IdempotencyStore{items: make(map[string]*StoredOutcome)}
}

func (s *IdempotencyStore) Begin(requestID string) (StoredOutcome, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if outcome, exists := s.items[requestID]; exists {
		return cloneOutcome(outcome), false
	}
	outcome := &StoredOutcome{}
	s.items[requestID] = outcome
	return StoredOutcome{}, true
}

func (s *IdempotencyStore) Get(requestID string) (StoredOutcome, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	outcome, exists := s.items[requestID]
	if !exists {
		return StoredOutcome{}, false
	}
	return cloneOutcome(outcome), true
}

func (s *IdempotencyStore) SetPending(requestID string, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if outcome := s.items[requestID]; outcome != nil {
		outcome.StatusCode = 202
		outcome.Body = append([]byte(nil), body...)
		outcome.Completed = false
	}
}

func (s *IdempotencyStore) Complete(requestID string, statusCode int, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	outcome := s.items[requestID]
	if outcome != nil {
		outcome.StatusCode = statusCode
		outcome.Body = append([]byte(nil), body...)
		outcome.Completed = true
	}
}

func cloneOutcome(outcome *StoredOutcome) StoredOutcome {
	return StoredOutcome{
		StatusCode: outcome.StatusCode,
		Body:       append([]byte(nil), outcome.Body...),
		Completed:  outcome.Completed,
	}
}
