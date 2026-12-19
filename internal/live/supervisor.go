package live

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lockchain-base/internal/events"
)

var DefaultReconnectBackoff = []time.Duration{
	time.Second,
	2 * time.Second,
	4 * time.Second,
	8 * time.Second,
	16 * time.Second,
	30 * time.Second,
}

type ClientFactory func(ClientOptions) (*Client, error)

type SupervisorOptions struct {
	ClientOptions      ClientOptions
	NewClient          ClientFactory
	RefreshCredentials func(context.Context) (ClientOptions, error)
	Backoff            []time.Duration
	OnState            func(ConnectionStatus)
	OnEvent            func(events.Event)
}

// Supervisor owns one active connection at a time and serializes reconnect
// attempts. Events from any retired generation are discarded.
type Supervisor struct {
	options SupervisorOptions

	stateCbMu  sync.Mutex
	mu         sync.RWMutex
	generation uint64
	started    bool
	stopped    bool
	running    bool
	current    *Client
	status     ConnectionStatus
	cancel     context.CancelFunc
	runDone    chan struct{}
}

func NewSupervisor(options SupervisorOptions) (*Supervisor, error) {
	if options.NewClient == nil {
		options.NewClient = NewClient
	}
	if len(options.Backoff) == 0 {
		options.Backoff = append([]time.Duration(nil), DefaultReconnectBackoff...)
	}
	for _, duration := range options.Backoff {
		if duration < 0 {
			return nil, fmt.Errorf("重连退避时长不能为负数")
		}
	}
	return &Supervisor{
		options: options,
		status: ConnectionStatus{
			State:        ConnectionConnecting,
			Room:         strings.TrimSpace(options.ClientOptions.Room),
			StatusDetail: "正在连接直播间",
		},
	}, nil
}

func (s *Supervisor) Run(ctx context.Context) error {
	s.mu.Lock()
	if s.started || s.stopped {
		s.mu.Unlock()
		if s.stopped {
			return context.Canceled
		}
		return errors.New("直播 supervisor 已启动")
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s.started = true
	s.running = true
	s.cancel = cancel
	s.runDone = done
	s.generation++
	initial := ConnectionStatus{
		State:        ConnectionConnecting,
		Room:         strings.TrimSpace(s.options.ClientOptions.Room),
		StatusDetail: "正在连接直播间",
	}
	s.status = initial
	s.mu.Unlock()

	s.stateCbMu.Lock()
	s.mu.Lock()
	if !s.stopped && s.running {
		callback := s.options.OnState
		s.mu.Unlock()
		if callback != nil {
			callback(initial)
		}
	} else {
		s.mu.Unlock()
	}
	s.stateCbMu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		s.running = false
		s.current = nil
		s.cancel = nil
		s.mu.Unlock()
		close(done)
	}()

	var backoffStep atomic.Int32
	reconnectCount := 0
	hostOffset := 0
	needRefreshCreds := false
	for {
		if runCtx.Err() != nil {
			return runCtx.Err()
		}
		if needRefreshCreds && s.options.RefreshCredentials != nil {
			if refreshed, rerr := s.options.RefreshCredentials(runCtx); rerr == nil {
				s.options.ClientOptions.Cookies = refreshed.Cookies
				s.options.ClientOptions.UID = refreshed.UID
				s.options.ClientOptions.ImgURL = refreshed.ImgURL
				s.options.ClientOptions.SubURL = refreshed.SubURL
			}
			needRefreshCreds = false
		}

		generation := s.nextGeneration()
		options := s.options.ClientOptions
		options.HostOffset = hostOffset
		options.OnState = func(status ConnectionStatus) {
			if status.State == ConnectionAuthenticated {
				backoffStep.Store(0)
			}
			s.acceptState(generation, status)
		}
		options.OnEvent = func(event events.Event) {
			s.acceptEvent(generation, event)
		}

		client, err := s.options.NewClient(options)
		if err != nil {
			return s.finishTerminal(
				NewLiveError("SUPERVISOR_INIT", "无法创建直播连接", true),
			)
		}
		s.mu.Lock()
		if generation != s.generation || runCtx.Err() != nil {
			s.mu.Unlock()
			client.Disconnect()
			return runCtx.Err()
		}
		s.current = client
		s.mu.Unlock()

		err = client.Run(runCtx)
		s.clearCurrent(generation)
		if runCtx.Err() != nil || errors.Is(err, context.Canceled) {
			return runCtx.Err()
		}
		if err == nil {
			err = NewLiveError(CodeNetwork, "弹幕连接已断开", false)
		}
		if terminalLiveError(err) {
			return s.finishTerminal(err)
		}
		if shouldRefreshCredentials(err) {
			needRefreshCreds = true
		}

		reconnectCount++
		delay := s.backoffDelay(int(backoffStep.Load()))
		hostOffset++
		s.setReconnecting(reconnectCount, delay, err)
		if !waitContext(runCtx, delay) {
			return runCtx.Err()
		}
		backoffStep.Add(1)
	}
}

func (s *Supervisor) Stop() {
	s.mu.Lock()
	s.stopped = true
	s.generation++
	cancel := s.cancel
	client := s.current
	done := s.runDone
	status := ConnectionStatus{
		State:        ConnectionDisconnected,
		Room:         strings.TrimSpace(s.options.ClientOptions.Room),
		StatusDetail: "已断开",
	}
	s.status = status
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if client != nil {
		client.Disconnect()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	s.stateCbMu.Lock()
	s.mu.Lock()
	s.status = status
	callback := s.options.OnState
	s.mu.Unlock()
	if callback != nil {
		callback(status)
	}
	s.stateCbMu.Unlock()
}

func (s *Supervisor) Status() ConnectionStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

func (s *Supervisor) Running() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

func (s *Supervisor) nextGeneration() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	return s.generation
}

func (s *Supervisor) clearCurrent(generation uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation == s.generation {
		s.current = nil
	}
}

func (s *Supervisor) acceptState(generation uint64, status ConnectionStatus) {
	if status.State == ConnectionError {
		return
	}
	s.stateCbMu.Lock()
	defer s.stateCbMu.Unlock()
	s.mu.Lock()
	if generation != s.generation || !s.running || s.stopped {
		s.mu.Unlock()
		return
	}
	if status.State == ConnectionConnecting && s.status.ReconnectCount > 0 {
		status.State = ConnectionReconnecting
		status.StatusDetail = "正在重新连接直播间"
	}
	merged := mergeConnectionStatus(s.status, status)
	merged.ReconnectCount = s.status.ReconnectCount
	s.status = merged
	callback := s.options.OnState
	s.mu.Unlock()
	if callback != nil {
		callback(merged)
	}
}

func (s *Supervisor) acceptEvent(generation uint64, event events.Event) {
	s.mu.RLock()
	allowed := generation == s.generation && s.running
	callback := s.options.OnEvent
	s.mu.RUnlock()
	if allowed && callback != nil {
		callback(event)
	}
}

func (s *Supervisor) setReconnecting(reconnectCount int, delay time.Duration, cause error) {
	s.stateCbMu.Lock()
	defer s.stateCbMu.Unlock()
	s.mu.Lock()
	if s.stopped || !s.running {
		s.mu.Unlock()
		return
	}
	status := mergeConnectionStatus(s.status, ConnectionStatus{
		State:          ConnectionReconnecting,
		Room:           strings.TrimSpace(s.options.ClientOptions.Room),
		LastErrorCode:  liveErrorCode(cause),
		StatusDetail:   reconnectDetail(delay),
		ReconnectCount: reconnectCount,
	})
	status.ReconnectCount = reconnectCount
	s.status = status
	callback := s.options.OnState
	s.mu.Unlock()
	if callback != nil {
		callback(status)
	}
}

func (s *Supervisor) finishTerminal(err error) error {
	code := liveErrorCode(err)
	message := "直播连接终止"
	if liveErr := asLiveError(err); liveErr != nil {
		message = liveErr.Message
	}
	s.stateCbMu.Lock()
	defer s.stateCbMu.Unlock()
	s.mu.Lock()
	if s.stopped || !s.running {
		s.mu.Unlock()
		return err
	}
	status := mergeConnectionStatus(s.status, ConnectionStatus{
		State:         ConnectionError,
		Room:          strings.TrimSpace(s.options.ClientOptions.Room),
		LastErrorCode: code,
		StatusDetail:  message,
		Terminal:      true,
	})
	status.ReconnectCount = s.status.ReconnectCount
	s.status = status
	callback := s.options.OnState
	s.mu.Unlock()
	if callback != nil {
		callback(status)
	}
	return err
}

func (s *Supervisor) backoffDelay(index int) time.Duration {
	if index < 0 {
		index = 0
	}
	if index >= len(s.options.Backoff) {
		index = len(s.options.Backoff) - 1
	}
	return s.options.Backoff[index]
}

func (s *Supervisor) notifyState(status ConnectionStatus) {
	if s.options.OnState != nil {
		s.options.OnState(status)
	}
}

func terminalLiveError(err error) bool {
	liveErr := asLiveError(err)
	return liveErr != nil && liveErr.Terminal
}

func asLiveError(err error) *LiveError {
	var liveErr *LiveError
	if errors.As(err, &liveErr) {
		return liveErr
	}
	return nil
}

func shouldRefreshCredentials(err error) bool {
	code := liveErrorCode(err)
	return code == CodeWbiInvalid || code == CodeRiskControl || code == CodeWSSAuth || strings.HasPrefix(code, "DANMU_")
}

func liveErrorCode(err error) string {
	if liveErr := asLiveError(err); liveErr != nil {
		return liveErr.Code
	}
	if errors.Is(err, context.Canceled) {
		return ""
	}
	return CodeNetwork
}

func reconnectDetail(delay time.Duration) string {
	seconds := int(delay.Round(time.Second) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	return fmt.Sprintf("连接中断，%d 秒后重连", seconds)
}

func waitContext(ctx context.Context, duration time.Duration) bool {
	if duration <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func mergeConnectionStatus(current, next ConnectionStatus) ConnectionStatus {
	if next.Room == "" {
		next.Room = current.Room
	}
	if next.RealRoom == 0 {
		next.RealRoom = current.RealRoom
	}
	if next.AnchorUID == 0 {
		next.AnchorUID = current.AnchorUID
	}
	if next.LastConnectedAt == "" {
		next.LastConnectedAt = current.LastConnectedAt
	}
	if next.Popularity == 0 {
		next.Popularity = current.Popularity
	}
	if next.LastEventKind == "" {
		next.LastEventKind = current.LastEventKind
	}
	if next.LastEventAt == "" {
		next.LastEventAt = current.LastEventAt
	}
	if next.LastErrorCode == "" && next.State == ConnectionReconnecting {
		next.LastErrorCode = current.LastErrorCode
	}
	if next.State == ConnectionAuthenticated {
		next.LastErrorCode = ""
	}
	return next
}
