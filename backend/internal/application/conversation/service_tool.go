package conversation

import (
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
)

func (s *Service) resolveSkillSelectionLimit() int {
	maxTools := s.cfg.Snapshot().MaxSelectedSkillsPerMessage
	if maxTools <= 0 {
		maxTools = config.DefaultMaxSelectedSkillsPerMessage
	}
	if maxTools > config.MaxSelectedSkillsPerMessage {
		maxTools = config.MaxSelectedSkillsPerMessage
	}
	return maxTools
}

func (s *Service) resolveMaxLLMCallsPerRun() int {
	maxCalls := s.cfg.Snapshot().MaxLLMCallsPerRun
	if maxCalls <= 0 {
		maxCalls = 5
	}
	if maxCalls < 2 {
		maxCalls = 2
	}
	if maxCalls > 32 {
		maxCalls = 32
	}
	return maxCalls
}
