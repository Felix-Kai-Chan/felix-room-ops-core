package engine

import "errors"

// Sentinel errors returned by RuleSet implementations. Callers use
// errors.Is to classify failures (e.g. to decide between a WS error reply
// and a silent drop).
var (
	ErrInvalidConfig  = errors.New("engine: invalid config")
	ErrUnknownAction  = errors.New("engine: unknown action")
	ErrWrongPhase     = errors.New("engine: action not allowed in current phase")
	ErrGameFinished   = errors.New("engine: game already finished")
	ErrActorNotInGame = errors.New("engine: actor not in game")
	ErrActorDead      = errors.New("engine: actor is not alive")
	ErrForbidden      = errors.New("engine: actor role may not perform action")
	ErrInvalidTarget  = errors.New("engine: invalid target")
)
