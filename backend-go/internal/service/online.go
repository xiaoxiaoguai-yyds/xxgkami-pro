package service

import (
	"sort"
	"sync"
	"time"
)

type OnlineUser struct {
	UserID         uint      `json:"userId"`
	Username       string    `json:"username"`
	Nickname       string    `json:"nickname"`
	SessionID      string    `json:"sessionId"`
	IPAddress      string    `json:"ipAddress"`
	LoginTime      time.Time `json:"loginTime"`
	LastActiveTime time.Time `json:"lastActiveTime"`
}

type OnlineUserService struct {
	mu    sync.RWMutex
	users map[uint]*OnlineUser
}

func NewOnlineUserService() *OnlineUserService {
	return &OnlineUserService{users: map[uint]*OnlineUser{}}
}

const onlineTimeout = 30 * time.Minute

func (s *OnlineUserService) UserOnline(userID uint, username, nickname, sessionID, ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[userID] = &OnlineUser{UserID: userID, Username: username, Nickname: nickname,
		SessionID: sessionID, IPAddress: ip, LoginTime: time.Now(), LastActiveTime: time.Now()}
}

func (s *OnlineUserService) UserOffline(userID uint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.users, userID)
}

func (s *OnlineUserService) UpdateActivity(userID uint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.users[userID]; ok {
		u.LastActiveTime = time.Now()
	}
}

func (s *OnlineUserService) IsOnline(userID uint) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return false
	}
	if time.Since(u.LastActiveTime) > onlineTimeout {
		delete(s.users, userID)
		return false
	}
	return true
}

func (s *OnlineUserService) List() []OnlineUser {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]OnlineUser, 0, len(s.users))
	for id, u := range s.users {
		if time.Since(u.LastActiveTime) > onlineTimeout {
			delete(s.users, id)
			continue
		}
		out = append(out, *u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LoginTime.After(out[j].LoginTime) })
	return out
}
